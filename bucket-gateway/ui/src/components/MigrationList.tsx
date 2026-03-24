import { useNavigate } from 'react-router-dom';
import { useMigrations, useDeleteMigration } from '../hooks/useMigrations';
import type { Migration } from '../api/types';

function MigrationList() {
  const navigate = useNavigate();
  const { data, isLoading, error } = useMigrations();
  const deleteMutation = useDeleteMigration();

  const handleRowClick = (name: string) => {
    navigate(`/migration/${name}`);
  };

  const handleDelete = (e: React.MouseEvent, name: string) => {
    e.stopPropagation();
    if (window.confirm(`Are you sure you want to delete migration "${name}"?`)) {
      deleteMutation.mutate(name);
    }
  };

  const getPhaseClass = (phase: string): string => {
    const phaseMap: Record<string, string> = {
      Pending: 'badge-pending',
      Copying: 'badge-copying',
      Syncing: 'badge-syncing',
      Cutover: 'badge-cutover',
      Completed: 'badge-completed',
      Failed: 'badge-failed',
    };
    return phaseMap[phase] || 'badge-pending';
  };

  const formatDate = (dateString?: string): string => {
    if (!dateString) return '-';
    return new Date(dateString).toLocaleString();
  };

  if (isLoading) {
    return (
      <div className="loading">
        <p>Loading migrations...</p>
      </div>
    );
  }

  if (error) {
    return (
      <div className="card">
        <div className="error">
          <h3>Error loading migrations</h3>
          <p>{(error as Error).message}</p>
        </div>
      </div>
    );
  }

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
        <h2>Migrations</h2>
        <button className="button button-primary" onClick={() => navigate('/new')}>
          Create Migration
        </button>
      </div>

      {!data || data.items.length === 0 ? (
        <div className="card">
          <div className="empty-state">
            <h3>No migrations found</h3>
            <p>Create your first migration to get started with zero-downtime cloud migrations.</p>
            <button
              className="button button-primary"
              onClick={() => navigate('/new')}
              style={{ marginTop: '20px' }}
            >
              Create Migration
            </button>
          </div>
        </div>
      ) : (
        <div className="card">
          <table className="table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Bucket</th>
                <th>Source → Destination</th>
                <th>Phase</th>
                <th>Progress</th>
                <th>Created</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((migration: Migration) => (
                <tr key={migration.name} onClick={() => handleRowClick(migration.name)}>
                  <td><strong>{migration.name}</strong></td>
                  <td>{migration.bucketRef}</td>
                  <td>
                    <span style={{ fontSize: '12px', color: '#666' }}>
                      {migration.source.provider}/{migration.source.region} →{' '}
                      {migration.destination.provider}/{migration.destination.region}
                    </span>
                  </td>
                  <td>
                    <span className={`badge ${getPhaseClass(migration.phase)}`}>
                      {migration.phase}
                    </span>
                    {migration.paused && (
                      <span className="badge badge-pending" style={{ marginLeft: '8px' }}>
                        Paused
                      </span>
                    )}
                  </td>
                  <td>
                    <div style={{ minWidth: '100px' }}>
                      <div className="progress-bar" style={{ height: '8px' }}>
                        <div
                          className="progress-bar-fill"
                          style={{ width: `${migration.progress.percentComplete || 0}%` }}
                        />
                      </div>
                      <span style={{ fontSize: '12px', color: '#666' }}>
                        {migration.progress.percentComplete?.toFixed(1) || 0}%
                      </span>
                    </div>
                  </td>
                  <td style={{ fontSize: '12px', color: '#666' }}>
                    {formatDate(migration.createdAt)}
                  </td>
                  <td>
                    <button
                      className="button button-danger"
                      onClick={(e) => handleDelete(e, migration.name)}
                      disabled={deleteMutation.isPending}
                      style={{ padding: '6px 12px', fontSize: '12px' }}
                    >
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <div style={{ marginTop: '20px', fontSize: '14px', color: '#666' }}>
            Total: {data.total} migration{data.total !== 1 ? 's' : ''}
          </div>
        </div>
      )}
    </div>
  );
}

export default MigrationList;
