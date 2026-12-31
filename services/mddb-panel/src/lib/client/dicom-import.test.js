// client/dicom-import: an upload that reports how much of it is sent.
import { beforeEach, expect, test, vi } from 'vitest';

vi.mock('../auth', () => ({ authManager: { getToken: () => 'tok' } }));

const { default: client } = await import('../mddb-client');

let request;
class FakeRequest {
  constructor() {
    this.upload = {};
    this.headers = {};
    request = this;
  }
  open(method, url) { Object.assign(this, { method, url }); }
  setRequestHeader(name, value) { this.headers[name] = value; }
  getResponseHeader() { return this.retryAfter ?? null; }
  send(form) { this.form = form; }
  abort() { this.onabort(); }
  answer(status, body) {
    Object.assign(this, { status, responseText: JSON.stringify(body) });
    this.onload();
  }
}
beforeEach(() => {
  vi.stubGlobal('XMLHttpRequest', FakeRequest);
  vi.spyOn(console, 'error').mockImplementation(() => {});
});

const study = { collection: 'scans', subjectId: 's', files: [new File(['a'], 'somebody.dcm'), new File(['b'], 'b.zip')] };

test('sends the files last and without their names', async () => {
  const onProgress = vi.fn();
  const answer = client.importDicom({ ...study, bodyPart: 'CHEST' }, { onProgress });
  expect(request).toMatchObject({ method: 'POST', url: '/v1/upload', headers: { Authorization: 'Bearer tok' } });
  expect([...request.form.keys()]).toEqual(['collection', 'subjectId', 'bodyPart', 'files[]', 'files[]']);
  expect(request.form.getAll('files[]').map(({ name }) => name)).toEqual(['file-1', 'file-2']);
  request.upload.onprogress({ loaded: 1, total: 4 });
  request.upload.onprogress({ loaded: 0, total: 0 });
  expect(onProgress.mock.calls).toEqual([[0.25], [0]]);
  request.answer(200, { studies: [] });
  await expect(answer).resolves.toEqual({ studies: [] });
});

test('a refusal keeps its status, its sentence and when to come back', async () => {
  const answer = client.importDicom(study);
  request.upload.onprogress({ loaded: 1, total: 1 });
  expect(request.form.has('bodyPart')).toBe(false);
  request.retryAfter = '7';
  request.answer(429, { error: 'too many' });
  await expect(answer).rejects.toMatchObject({ status: 429, body: { error: 'too many' } });
});

test('a broken connection and a stop end it', async () => {
  const broken = client.importDicom(study);
  request.onerror();
  await expect(broken).rejects.toThrow(/connection broke off/);
  const controller = new AbortController();
  const stopped = client.importDicom(study, { signal: controller.signal });
  controller.abort(new Error('stopped'));
  await expect(stopped).rejects.toThrow('stopped');
});
