// Thin wrapper around tus-js-client: one resumable upload per file.

import { DetailedError, Upload } from 'tus-js-client';

export interface UploadCallbacks {
  onProgress(sent: number, total: number): void;
  onSuccess(): void;
  onError(message: string): void;
}

const CHUNK_SIZE = 8 * 1024 * 1024;
// Wait progressively longer between retries; covers a phone briefly losing
// Wi-Fi or the screen locking for a while.
const RETRY_DELAYS = [0, 1000, 3000, 5000, 10000, 20000];

/**
 * Starts (or resumes, if this browser already sent part of the same file)
 * uploading `file`. Returns the Upload so the caller could abort it.
 */
export async function startUpload(file: File, cb: UploadCallbacks): Promise<Upload> {
  const upload = new Upload(file, {
    endpoint: '/files/',
    chunkSize: CHUNK_SIZE,
    retryDelays: RETRY_DELAYS,
    metadata: {
      name: file.name,
      mime: file.type,
      lastModified: String(file.lastModified),
    },
    removeFingerprintOnSuccess: true,
    onProgress: cb.onProgress,
    onSuccess: cb.onSuccess,
    onError: (err) => cb.onError(describeError(err)),
  });

  const previous = await upload.findPreviousUploads();
  if (previous.length > 0) upload.resumeFromPreviousUpload(previous[0]);
  upload.start();
  return upload;
}

function describeError(err: Error): string {
  const status = err instanceof DetailedError ? err.originalResponse?.getStatus() : undefined;
  switch (status) {
    case 401:
      return '連線已失效，請重新掃描電腦上的 QR code';
    case 503:
      return '電腦上的輸出資料夾無法使用';
    case undefined:
    case 0:
      return '連不上電腦';
    default:
      return `上傳失敗（${status}）`;
  }
}
