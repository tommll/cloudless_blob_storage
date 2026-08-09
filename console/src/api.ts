// Thin client over the bucket-gateway HTTP surface.
//
// Two distinct APIs live behind the same host:
//   * the S3-style data plane at the root path: /{bucket}, /{bucket}/{key}
//   * the migration control plane at /api/v1/migrations
//
// In dev both are reached through the /gw proxy (see vite.config.ts) so the
// data-plane paths don't collide with the console's own routes.

const GATEWAY_KEY = 'cloudless-blob.gateway-url';

export function getGatewayUrl(): string {
  return localStorage.getItem(GATEWAY_KEY) || '/gw';
}

export function setGatewayUrl(url: string): void {
  const trimmed = url.trim().replace(/\/+$/, '');
  if (trimmed) {
    localStorage.setItem(GATEWAY_KEY, trimmed);
  } else {
    localStorage.removeItem(GATEWAY_KEY);
  }
}

function gw(path: string): string {
  return `${getGatewayUrl()}${path}`;
}

/** Encodes an object key while keeping `/` separators readable in the URL. */
function encodeKey(key: string): string {
  return key.split('/').map(encodeURIComponent).join('/');
}

async function failure(res: Response): Promise<Error> {
  const body = (await res.text()).trim();
  return new Error(body ? `${res.status}: ${body}` : `HTTP ${res.status}`);
}

// ---------------------------------------------------------------------------
// Objects (S3 data plane)
// ---------------------------------------------------------------------------

/**
 * Shape returned by the gateway's ListObjects handler. The Go structs carry no
 * json tags, so the field names arrive capitalized. The handler also labels the
 * response `application/xml` while writing JSON — the body is parsed as JSON.
 */
export interface ObjectInfo {
  Key: string;
  Size: number;
  ETag: string;
  ContentMD5: string;
  LastModified: string;
}

export interface ListResult {
  Objects: ObjectInfo[] | null;
  IsTruncated: boolean;
  NextMarker: string;
  CommonPrefixes: string[] | null;
}

export async function listObjects(
  bucket: string,
  prefix = '',
  marker = '',
): Promise<ListResult> {
  const params = new URLSearchParams();
  if (prefix) params.set('prefix', prefix);
  if (marker) params.set('marker', marker);
  const query = params.toString();

  const res = await fetch(gw(`/${encodeURIComponent(bucket)}${query ? `?${query}` : ''}`));
  if (!res.ok) throw await failure(res);

  const data = (await res.json()) as ListResult;
  return {
    Objects: data.Objects ?? [],
    IsTruncated: data.IsTruncated ?? false,
    NextMarker: data.NextMarker ?? '',
    CommonPrefixes: data.CommonPrefixes ?? [],
  };
}

/**
 * Uploads one object via PUT /{bucket}/{key}. Uses XMLHttpRequest rather than
 * fetch so the caller can render byte-level progress for large blobs.
 */
export function putObject(
  bucket: string,
  key: string,
  file: File,
  onProgress?: (fraction: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', gw(`/${encodeURIComponent(bucket)}/${encodeKey(key)}`));
    xhr.setRequestHeader('Content-Type', file.type || 'application/octet-stream');

    xhr.upload.onprogress = (event) => {
      if (onProgress && event.lengthComputable) {
        onProgress(event.loaded / event.total);
      }
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        onProgress?.(1);
        resolve();
      } else {
        reject(new Error(`${xhr.status}: ${xhr.responseText.trim() || 'upload failed'}`));
      }
    };
    xhr.onerror = () => reject(new Error('network error during upload'));
    xhr.send(file);
  });
}

export async function getObject(bucket: string, key: string): Promise<Blob> {
  const res = await fetch(gw(`/${encodeURIComponent(bucket)}/${encodeKey(key)}`));
  if (!res.ok) throw await failure(res);
  return res.blob();
}

export async function deleteObject(bucket: string, key: string): Promise<void> {
  const res = await fetch(gw(`/${encodeURIComponent(bucket)}/${encodeKey(key)}`), {
    method: 'DELETE',
  });
  if (!res.ok) throw await failure(res);
}

/**
 * Probes whether a logical bucket is routable. The gateway answers 404
 * "Bucket not found" for names missing from the routing table.
 */
export async function checkBucket(bucket: string): Promise<{ ok: boolean; detail: string }> {
  try {
    const res = await fetch(gw(`/${encodeURIComponent(bucket)}`));
    if (res.ok) return { ok: true, detail: 'routed' };
    return { ok: false, detail: (await res.text()).trim() || `HTTP ${res.status}` };
  } catch (err) {
    return { ok: false, detail: err instanceof Error ? err.message : 'unreachable' };
  }
}

// ---------------------------------------------------------------------------
// Gateway status
// ---------------------------------------------------------------------------

export interface GatewayStatus {
  reachable: boolean;
  detail: string;
}

/**
 * The gateway registers its S3 catch-all before /health, so /health is answered
 * by the ListObjects route. Any HTTP reply therefore proves reachability —
 * only a transport error means the gateway is down.
 */
export async function checkGateway(): Promise<GatewayStatus> {
  try {
    const res = await fetch(gw('/health'));
    if (res.ok) {
      return { reachable: true, detail: 'healthy' };
    }
    return { reachable: true, detail: `responding (HTTP ${res.status} on /health)` };
  } catch (err) {
    return { reachable: false, detail: err instanceof Error ? err.message : 'unreachable' };
  }
}

// ---------------------------------------------------------------------------
// Migrations (control plane)
// ---------------------------------------------------------------------------

export interface BucketLocation {
  provider: string;
  region: string;
  physicalName: string;
}

export interface MigrationProgress {
  totalObjects: number;
  copiedObjects: number;
  totalBytes: number;
  copiedBytes: number;
  percentComplete: number;
  estimatedTimeRemaining: number;
}

export interface Migration {
  name: string;
  bucketRef: string;
  source: BucketLocation;
  destination: BucketLocation;
  paused: boolean;
  phase: string;
  progress: MigrationProgress;
  startTime?: string;
  completionTime?: string;
  createdAt: string;
}

export interface CreateMigrationRequest {
  name: string;
  bucketRef: { name: string };
  source: BucketLocation;
  destination: BucketLocation;
  strategy?: { copyWorkers?: number; syncBeforeCutover?: boolean; deleteSourceAfter?: boolean };
}

export async function listMigrations(): Promise<Migration[]> {
  const res = await fetch(gw('/api/v1/migrations'));
  if (!res.ok) throw await failure(res);
  const data = (await res.json()) as { items: Migration[] | null };
  return data.items ?? [];
}

export async function createMigration(req: CreateMigrationRequest): Promise<Migration> {
  const res = await fetch(gw('/api/v1/migrations'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  if (!res.ok) throw await failure(res);
  return res.json();
}

export async function setMigrationPaused(name: string, paused: boolean): Promise<void> {
  const res = await fetch(gw(`/api/v1/migrations/${encodeURIComponent(name)}`), {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ paused }),
  });
  if (!res.ok) throw await failure(res);
}

export async function deleteMigration(name: string): Promise<void> {
  const res = await fetch(gw(`/api/v1/migrations/${encodeURIComponent(name)}`), {
    method: 'DELETE',
  });
  if (!res.ok) throw await failure(res);
}
