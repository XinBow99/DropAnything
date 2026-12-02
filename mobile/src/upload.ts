// Thin wrapper around tus-js-client: one resumable upload per file.

import { DetailedError, Upload } from 'tus-js-client';

export interface UploadCallbacks {
  onProgress(sent: number, total: number): void;
  /** `duplicate` is true when the computer already had this content. */
  onSuccess(duplicate: boolean): void;
  /** `retryable` is true for network and server trouble, false for errors retrying will not fix. */
  onError(message: string, retryable: boolean): void;
}

const CHUNK_SIZE = 8 * 1024 * 1024;
// Wait progressively longer between retries; covers a phone briefly losing
// Wi-Fi or the screen locking for a while.
const RETRY_DELAYS = [0, 1000, 3000, 5000, 10000, 20000];
const RESULT_HEADER = 'X-DropAnything-Result';

/**
 * Starts (or resumes, if this browser already sent part of the same content)
 * uploading `file`. Resuming is keyed by the content hash, so it works even
 * after the page was reloaded and the file picked again.
 */
export async function startUpload(file: File, hash: string, cb: UploadCallbacks): Promise<Upload> {
  const upload = new Upload(file, {
    endpoint: '/files/',
    chunkSize: CHUNK_SIZE,
    retryDelays: RETRY_DELAYS,
    metadata: {
      name: file.name,
      mime: file.type,
      lastModified: String(file.lastModified),
      hash,
    },
    fingerprint: () => Promise.resolve(`dropanything:${hash}`),
    removeFingerprintOnSuccess: true,
    onProgress: cb.onProgress,
    onSuccess: ({ lastResponse }) => cb.onSuccess(lastResponse.getHeader(RESULT_HEADER) === 'duplicate'),
    onError: (err) => {
      const status = err instanceof DetailedError ? err.originalResponse?.getStatus() : undefined;
      cb.onError(describeError(status), status === undefined || status === 0 || status >= 500);
    },
  });

  const previous = await upload.findPreviousUploads();
  if (previous.length > 0) upload.resumeFromPreviousUpload(previous[0]);
  upload.start();
  return upload;
}

function describeError(status: number | undefined): string {
  switch (status) {
    case 401:
      return '連線已失效，請重新掃描電腦上的 QR code';
    case 422:
      return '電腦收到的檔案和手機上的不一致，請重傳';
    case 503:
      return '電腦上的輸出資料夾無法使用';
    case undefined:
    case 0:
      return '連不上電腦';
    default:
      return `上傳失敗（${status}）`;
  }
}
