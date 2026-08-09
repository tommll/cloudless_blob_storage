import { useCallback, useEffect, useState } from 'react';
import {
  createMigration,
  deleteMigration,
  listMigrations,
  setMigrationPaused,
  type Migration,
} from '../api';
import { formatBytes, formatDate } from '../format';

const PROVIDERS = ['aws', 'azure', 'gcp', 'minio'];

const emptyForm = {
  name: '',
  bucketRef: '',
  sourceProvider: 'azure',
  sourcePhysicalName: '',
  sourceRegion: '',
  destProvider: 'aws',
  destPhysicalName: '',
  destRegion: '',
};

export default function Migrations() {
  const [migrations, setMigrations] = useState<Migration[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState(emptyForm);
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    try {
      setMigrations(await listMigrations());
      setError('');
    } catch (err) {
      // The gateway only mounts /api/v1/migrations when it has a K8s client.
      setError(
        `${err} — the migration API is only available when the gateway can reach Kubernetes.`,
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    const timer = setInterval(load, 5000);
    return () => clearInterval(timer);
  }, [load]);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setSubmitting(true);
    try {
      await createMigration({
        name: form.name,
        bucketRef: { name: form.bucketRef },
        source: {
          provider: form.sourceProvider,
          region: form.sourceRegion,
          physicalName: form.sourcePhysicalName,
        },
        destination: {
          provider: form.destProvider,
          region: form.destRegion,
          physicalName: form.destPhysicalName,
        },
      });
      setForm(emptyForm);
      setShowForm(false);
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const remove = async (name: string) => {
    if (!window.confirm(`Delete migration "${name}"?`)) return;
    try {
      await deleteMigration(name);
      await load();
    } catch (err) {
      setError(String(err));
    }
  };

  const togglePause = async (migration: Migration) => {
    try {
      await setMigrationPaused(migration.name, !migration.paused);
      await load();
    } catch (err) {
      setError(String(err));
    }
  };

  const field = (key: keyof typeof form) => ({
    value: form[key],
    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
      setForm({ ...form, [key]: e.target.value }),
  });

  return (
    <div>
      <div className="card">
        <div className="card-title">
          <h2>Migrations</h2>
          <button className="button button-primary" onClick={() => setShowForm(!showForm)}>
            {showForm ? 'Cancel' : 'New migration'}
          </button>
        </div>

        {showForm && (
          <form onSubmit={submit}>
            <div className="grid">
              <label>
                Name
                <input className="input" required placeholder="migrate-photos" {...field('name')} />
              </label>
              <label>
                Logical bucket
                <input className="input" required placeholder="photos" {...field('bucketRef')} />
              </label>
            </div>

            <div className="grid">
              <label>
                Source provider
                <select className="input" {...field('sourceProvider')}>
                  {PROVIDERS.map((p) => (
                    <option key={p}>{p}</option>
                  ))}
                </select>
              </label>
              <label>
                Source physical name
                <input className="input" required placeholder="photos-azure" {...field('sourcePhysicalName')} />
              </label>
              <label>
                Source region
                <input className="input" placeholder="eastus" {...field('sourceRegion')} />
              </label>
            </div>

            <div className="grid">
              <label>
                Destination provider
                <select className="input" {...field('destProvider')}>
                  {PROVIDERS.map((p) => (
                    <option key={p}>{p}</option>
                  ))}
                </select>
              </label>
              <label>
                Destination physical name
                <input className="input" required placeholder="photos-s3" {...field('destPhysicalName')} />
              </label>
              <label>
                Destination region
                <input className="input" placeholder="us-east-1" {...field('destRegion')} />
              </label>
            </div>

            <button className="button button-primary" type="submit" disabled={submitting}>
              {submitting ? 'Creating…' : 'Create migration'}
            </button>
          </form>
        )}

        {error && <p className="error">{error}</p>}
      </div>

      <div className="card">
        {loading ? (
          <p className="empty">Loading…</p>
        ) : migrations.length === 0 ? (
          <p className="empty">No migrations.</p>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Bucket</th>
                <th>Route</th>
                <th>Phase</th>
                <th>Progress</th>
                <th>Started</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {migrations.map((m) => (
                <tr key={m.name}>
                  <td className="mono">{m.name}</td>
                  <td>{m.bucketRef}</td>
                  <td className="mono">
                    {m.source.provider}/{m.source.physicalName} → {m.destination.provider}/
                    {m.destination.physicalName}
                  </td>
                  <td>
                    <span className="badge">{m.paused ? 'paused' : m.phase || 'pending'}</span>
                  </td>
                  <td>
                    <span className="progress">
                      <span
                        className="progress-fill"
                        style={{ width: `${m.progress?.percentComplete ?? 0}%` }}
                      />
                    </span>
                    <small>
                      {m.progress?.copiedObjects ?? 0}/{m.progress?.totalObjects ?? 0} objects ·{' '}
                      {formatBytes(m.progress?.copiedBytes ?? 0)}
                    </small>
                  </td>
                  <td>{formatDate(m.startTime)}</td>
                  <td className="row-actions">
                    <button className="link" onClick={() => togglePause(m)}>
                      {m.paused ? 'Resume' : 'Pause'}
                    </button>
                    <button className="link link-danger" onClick={() => remove(m.name)}>
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
