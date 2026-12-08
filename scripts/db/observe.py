#!/usr/bin/env python3
import json
import urllib.parse
import urllib.request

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
