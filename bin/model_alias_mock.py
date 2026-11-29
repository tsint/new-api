#!/usr/bin/env python3
"""Local upstream fixture for model alias verification; no external API calls.
Run: python3 bin/model_alias_mock.py [port] [request-log.jsonl]
Configure gateway channel base URLs as http://127.0.0.1:PORT/a and /b.
"""
import json
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 3118
LOG = sys.argv[2] if len(sys.argv) > 2 else '/tmp/new-api-model-alias-requests.jsonl'


class Upstream(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_json({'object': 'list', 'data': [
            {'id': 'gpt-4o', 'object': 'model'},
            {'id': 'gpt-4o-mini', 'object': 'model'},
        ]})

    def send_json(self, data):
        body = json.dumps(data).encode()
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        if self.headers.get('Transfer-Encoding', '').lower() == 'chunked':
            chunks = []
            while True:
                size = int(self.rfile.readline().split(b';', 1)[0], 16)
                if not size:
                    while self.rfile.readline().strip():
                        pass
                    break
                chunks.append(self.rfile.read(size))
                self.rfile.read(2)
            body = b''.join(chunks)
        else:
            body = self.rfile.read(int(self.headers.get('Content-Length', 0)))
        request = json.loads(body)
        record = {'path': self.path, 'model': request.get('model'),
                  'stream': request.get('stream', False)}
        with open(LOG, 'a') as output:
            output.write(json.dumps(record) + '\n')
        content = f"upstream={self.path.split('/')[1]}; model={request.get('model')}"
        base = {'id': 'chatcmpl-alias-test', 'created': int(time.time()),
                'model': request.get('model')}
        if request.get('stream'):
            self.send_response(200)
            self.send_header('Content-Type', 'text/event-stream')
            self.end_headers()
            for delta, finish in [({'role': 'assistant', 'content': content}, None), ({}, 'stop')]:
                chunk = dict(base, object='chat.completion.chunk', choices=[
                    {'index': 0, 'delta': delta, 'finish_reason': finish}])
                self.wfile.write(('data: ' + json.dumps(chunk) + '\n\n').encode())
            self.wfile.write(b'data: [DONE]\n\n')
            self.wfile.flush()
        else:
            self.send_json(dict(base, object='chat.completion', choices=[
                {'index': 0, 'message': {'role': 'assistant', 'content': content},
                 'finish_reason': 'stop'}], usage={
                     'prompt_tokens': 1, 'completion_tokens': 1, 'total_tokens': 2}))


print(f'Mock upstream on http://127.0.0.1:{PORT}; requests: {LOG}', flush=True)
ThreadingHTTPServer(('127.0.0.1', PORT), Upstream).serve_forever()
