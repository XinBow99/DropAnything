// Calls to the computer's JSON API.

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

export interface CheckFile {
  hash: string;
  size: number;
  name: string;
  mime: string;
  lastModified: number;
}

export interface Status {
  device: string;
  connectedAt: string;
  stored: number;
  skipped: number;
  failed: number;
  storedBytes: number;
}

/** What the computer did with this session's files so far. */
export async function getStatus(): Promise<Status> {
  const res = await fetch('/api/status');
  if (!res.ok) throw new ApiError(res.status, `狀態查詢失敗（${res.status}）`);
  return (await res.json()) as Status;
}

/** Returns the hashes the computer does not have yet (i.e. must be uploaded). */
export async function checkFiles(files: CheckFile[]): Promise<Set<string>> {
  let res: Response;
  try {
    res = await fetch('/api/check', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(files),
    });
  } catch {
    throw new ApiError(0, '連不上電腦');
  }
  if (res.status === 401) throw new ApiError(401, '連線已失效，請重新掃描電腦上的 QR code');
  if (!res.ok) throw new ApiError(res.status, `檢查失敗（${res.status}）`);
  const body = (await res.json()) as { needed: string[] };
  return new Set(body.needed);
}
