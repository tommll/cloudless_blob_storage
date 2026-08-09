import { useCallback, useEffect, useRef, useState } from 'react';
import {
  checkBucket,
  deleteObject,
  getObject,
  listObjects,
  putObject,
  type ObjectInfo,
} from '../api';
import { formatBytes, formatDate } from '../format';

interface Upload {
  key: string;
  progress: number;
  error?: string;
}

interface Props {
  bucket: string;
}

export default function ObjectBrowser({ bucket }: Props) {
  const [objects, setObjects] = useState<ObjectInfo[]>([]);
  const [prefix, setPrefix] = useState('');
  const [prefixInput, setPrefixInput] = useState('');
  const [nextMarker, setNextMarker] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [uploads, setUploads] = useState<Upload[]>([]);
  const [uploadPrefix, setUploadPrefix] = useState('');
  const fileInput = useRef<HTMLInputElement>(null);

  const load = useCallback(
    async (activePrefix: string) => {
      setLoading(true);
      setError('');
      try {
        const result = await listObjects(bucket, activePrefix);
        setObjects(result.Objects ?? []);
        setNextMarker(result.IsTruncated ? result.NextMarker : '');
      } catch (err) {
        // A 404 here usually means the logical bucket has no route yet.
        const probe = await checkBucket(bucket);
        setObjects([]);
        setNextMarker('');
        setError(probe.ok ? String(err) : `Bucket "${bucket}" is not routable — ${probe.detail}`);
      } finally {
        setLoading(false);
      }
    },
    [bucket],
  );

  useEffect(() => {
    setPrefix('');
    setPrefixInput('');
    setUploads([]);
    load('');
  }, [bucket, load]);

  const loadMore = async () => {
    if (!nextMarker) return;
    setLoading(true);
    try {
      const result = await listObjects(bucket, prefix, nextMarker);
      setObjects((current) => [...current, ...(result.Objects ?? [])]);
      setNextMarker(result.IsTruncated ? result.NextMarker : '');
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const applyPrefix = (event: React.FormEvent) => {
    event.preventDefault();
    setPrefix(prefixInput);
    load(prefixInput);
  };

  const upload = async (files: FileList | null) => {
    if (!files || files.length === 0) return;

    const normalizedPrefix = uploadPrefix.trim().replace(/^\/+/, '');
    const folder = normalizedPrefix && !normalizedPrefix.endsWith('/')
      ? `${normalizedPrefix}/`
      : normalizedPrefix;

    const queued: Upload[] = Array.from(files).map((file) => ({
      key: `${folder}${file.name}`,
      progress: 0,
    }));
    setUploads(queued);

    for (let i = 0; i < files.length; i += 1) {
      const file = files[i];
      const key = queued[i].key;
      try {
        await putObject(bucket, key, file, (fraction) => {
          setUploads((current) =>
            current.map((u) => (u.key === key ? { ...u, progress: fraction } : u)),
          );
        });
      } catch (err) {
        setUploads((current) =>
          current.map((u) => (u.key === key ? { ...u, error: String(err) } : u)),
        );
      }
    }

    if (fileInput.current) fileInput.current.value = '';
    await load(prefix);
  };

  const download = async (key: string) => {
    try {
      const blob = await getObject(bucket, key);
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = key.split('/').pop() || key;
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(String(err));
    }
  };

  const remove = async (key: string) => {
    if (!window.confirm(`Delete "${key}" from ${bucket}?`)) return;
    try {
      await deleteObject(bucket, key);
      setObjects((current) => current.filter((o) => o.Key !== key));
    } catch (err) {
      setError(String(err));
    }
  };

  return (
    <div>
      <div className="card">
        <div className="card-title">
          <h2>{bucket}</h2>
          <button className="button button-secondary" onClick={() => load(prefix)} disabled={loading}>
            {loading ? 'Loading…' : 'Refresh'}
          </button>
        </div>

        <div className="upload-row">
          <input
            className="input"
            placeholder="upload into prefix (optional, e.g. logs/2026/)"
            value={uploadPrefix}
            onChange={(e) => setUploadPrefix(e.target.value)}
          />
          <input
            ref={fileInput}
            type="file"
            multiple
            onChange={(e) => upload(e.target.files)}
            style={{ display: 'none' }}
          />
          <button className="button button-primary" onClick={() => fileInput.current?.click()}>
            Upload files
          </button>
        </div>

        {uploads.length > 0 && (
          <ul className="uploads">
            {uploads.map((u) => (
              <li key={u.key}>
                <span className="mono">{u.key}</span>
                {u.error ? (
                  <span className="error">{u.error}</span>
                ) : (
                  <span className="progress">
                    <span className="progress-fill" style={{ width: `${u.progress * 100}%` }} />
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="card">
        <form className="upload-row" onSubmit={applyPrefix}>
          <input
            className="input"
            placeholder="filter by prefix"
            value={prefixInput}
            onChange={(e) => setPrefixInput(e.target.value)}
          />
          <button className="button button-secondary" type="submit">
            Filter
          </button>
        </form>

        {error && <p className="error">{error}</p>}

        {objects.length === 0 && !loading && !error ? (
          <p className="empty">No objects{prefix ? ` under "${prefix}"` : ''} yet.</p>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Key</th>
                <th>Size</th>
                <th>Last modified</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {objects.map((object) => (
                <tr key={object.Key}>
                  <td className="mono">{object.Key}</td>
                  <td>{formatBytes(object.Size)}</td>
                  <td>{formatDate(object.LastModified)}</td>
                  <td className="row-actions">
                    <button className="link" onClick={() => download(object.Key)}>
                      Download
                    </button>
                    <button className="link link-danger" onClick={() => remove(object.Key)}>
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}

        {nextMarker && (
          <button className="button button-secondary" onClick={loadMore} disabled={loading}>
            Load more
          </button>
        )}
      </div>
    </div>
  );
}
