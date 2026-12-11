#!/usr/bin/env python3
import json
import subprocess
from datetime import datetime, timezone
from pathlib import Path
import urllib.parse
import urllib.request

print(datetime.now(timezone.utc).isoformat())

for name, query in [
    ('HTTP requests per second', 'sum by(service) (rate(http_requests_total{path!="/metrics",path!="/health"}[1m]))'),
    ('gRPC calls per second', 'sum by(service) (rate(grpc_requests_total[1m]))'),
    ('HTTP p95 seconds', 'histogram_quantile(0.95,sum by(le,service)(rate(http_request_duration_seconds_bucket[1m])))'),
]:
    url = 'http://localhost:9091/api/v1/query?' + urllib.parse.urlencode({'query': query})
    result = json.load(urllib.request.urlopen(url, timeout=10))
    assert result['status'] == 'success', result
    print(name)
    for item in result['data']['result']:
        print(' ', item['metric'], item['value'][1])

root = Path(__file__).resolve().parents[2]
for service in ('auth', 'messenger', 'media'):
    print(f'PostgreSQL connections: {service}', flush=True)
    subprocess.run(['sh', str(root / 'scripts/db/compose.sh'), 'exec', '-T', service + '-db',
                    'psql', '-X', '-U', service, '-d', service, '-c',
                    "select application_name, state, count(*) from pg_stat_activity "
                    "where usename=current_database() || '_app' group by 1,2 order by 1,2"], check=True)
