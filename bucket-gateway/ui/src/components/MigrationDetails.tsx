import { useParams, useNavigate } from 'react-router-dom';
import { useMigration, usePauseMigration, useResumeMigration, useDeleteMigration } from '../hooks/useMigrations';

function MigrationDetails() {
  const { name } = useParams<{ name: string }>();
  const navigate = useNavigate();
  const { data: migration, isLoading, error } = useMigration(name || '');
  const pauseMutation = usePauseMigration();
  const resumeMutation = useResumeMigration();
  const deleteMutation = useDeleteMigration();

  const handlePause = () => {
    if (name) {
      pauseMutation.mutate(name);
    }
  };

  const handleResume = () => {
    if (name) {
      resumeMutation.mutate(name);
    }
  };

  const handleDelete = () => {
    if (name && window.confirm(`Are you sure you want to delete migration "${name}"?`)) {
      deleteMutation.mutate(name, {
        onSuccess: () => navigate('/'),
      });
    }
  };

  const formatBytes = (bytes: number): string => {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${(bytes / Math.pow(k, i)).toFixed(2)} ${sizes[i]}`;
  };

  const formatTime = (seconds: number): string => {
    if (seconds === 0) return 'N/A';
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    if (hours > 0) return `~${hours}h ${minutes}m`;
    return `~${minutes}m`;
  };

  const getPhaseColor = (phase: string): string => {
    const colors: Record<string, string> = {
      Pending: '#9e9e9e',
      Copying: '#2196f3',
      Syncing: '#ff9800',
      Cutover: '#ff5722',
      Completed: '#4caf50',
      Failed: '#f44336',
    };
    return colors[phase] || '#9e9e9e';
  };

  if (isLoading) {
    return (
      <div className="loading">
        <p>Loading migration details...</p>
      </div>
    );
  }

  if (error || !migration) {
    return (
      <div className="card">
        <div className="error">
          <h3>Error loading migration</h3>
          <p>{error ? (error as Error).message : 'Migration not found'}</p>
          <button className="button button-primary" onClick={() => navigate('/')} style={{ marginTop: '20px' }}>
            Back to List
          </button>
        </div>
      </div>
    );
  }

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
        <div>
          <button className="button button-secondary" onClick={() => navigate('/')} style={{ marginRight: '10px' }}>
            ← Back
          </button>
          <span style={{ fontSize: '24px', fontWeight: 'bold' }}>{migration.name}</span>
        </div>
        <div style={{ display: 'flex', gap: '10px' }}>
          {migration.paused ? (
            <button
              className="button button-primary"
              onClick={handleResume}
              disabled={resumeMutation.isPending || migration.phase === 'Completed' || migration.phase === 'Failed'}
            >
              Resume
            </button>
          ) : (
            <button
              className="button button-secondary"
              onClick={handlePause}
              disabled={pauseMutation.isPending || migration.phase === 'Completed' || migration.phase === 'Failed'}
            >
              Pause
            </button>
          )}
          <button
            className="button button-danger"
            onClick={handleDelete}
            disabled={deleteMutation.isPending}
          >
            Delete
          </button>
        </div>
      </div>

      <div className="card">
        <h3>Phase Status</h3>
        <div style={{ display: 'flex', alignItems: 'center', gap: '20px', marginTop: '20px' }}>
          {['Pending', 'Copying', 'Syncing', 'Cutover', 'Completed'].map((phase, index) => (
            <div key={phase} style={{ display: 'flex', alignItems: 'center', flex: 1 }}>
              <div
                style={{
                  width: '40px',
                  height: '40px',
                  borderRadius: '50%',
                  backgroundColor: migration.phase === phase || (migration.phase === 'Failed' && index < 4) ? getPhaseColor(migration.phase) : '#e0e0e0',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  color: 'white',
                  fontWeight: 'bold',
                  fontSize: '14px',
                }}
              >
                {index + 1}
              </div>
              <div style={{ marginLeft: '10px', flex: 1 }}>
                <div style={{ fontWeight: migration.phase === phase ? 'bold' : 'normal' }}>{phase}</div>
                {index < 4 && (
                  <div
                    style={{
                      height: '2px',
                      backgroundColor: '#e0e0e0',
                      marginTop: '5px',
                    }}
                  />
                )}
              </div>
            </div>
          ))}
        </div>
        {migration.phase === 'Failed' && (
          <div style={{ marginTop: '20px', padding: '10px', backgroundColor: '#ffebee', borderRadius: '4px', color: '#c62828' }}>
            Migration failed. Check the logs for more details.
          </div>
        )}
        {migration.paused && (
          <div style={{ marginTop: '20px', padding: '10px', backgroundColor: '#fff3e0', borderRadius: '4px', color: '#e65100' }}>
            Migration is paused. Click Resume to continue.
          </div>
        )}
      </div>

      <div className="card">
        <h3>Progress</h3>
        <div className="progress-bar" style={{ marginTop: '20px' }}>
          <div
            className="progress-bar-fill"
            style={{ width: `${migration.progress.percentComplete || 0}%` }}
          />
        </div>
        <div style={{ textAlign: 'center', marginTop: '10px', fontSize: '24px', fontWeight: 'bold', color: '#333' }}>
          {migration.progress.percentComplete?.toFixed(1) || 0}%
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '20px', marginTop: '30px' }}>
          <div>
            <div style={{ fontSize: '14px', color: '#666' }}>Objects</div>
            <div style={{ fontSize: '18px', fontWeight: 'bold', marginTop: '5px' }}>
              {migration.progress.copiedObjects.toLocaleString()} / {migration.progress.totalObjects.toLocaleString()}
            </div>
          </div>
          <div>
            <div style={{ fontSize: '14px', color: '#666' }}>Data</div>
            <div style={{ fontSize: '18px', fontWeight: 'bold', marginTop: '5px' }}>
              {formatBytes(migration.progress.copiedBytes)} / {formatBytes(migration.progress.totalBytes)}
            </div>
          </div>
          <div>
            <div style={{ fontSize: '14px', color: '#666' }}>Estimated Time Remaining</div>
            <div style={{ fontSize: '18px', fontWeight: 'bold', marginTop: '5px' }}>
              {formatTime(migration.progress.estimatedTimeRemaining)}
            </div>
          </div>
          <div>
            <div style={{ fontSize: '14px', color: '#666' }}>Start Time</div>
            <div style={{ fontSize: '18px', fontWeight: 'bold', marginTop: '5px' }}>
              {migration.startTime ? new Date(migration.startTime).toLocaleString() : 'Not started'}
            </div>
          </div>
        </div>
      </div>

      <div className="card">
        <h3>Migration Details</h3>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '30px', marginTop: '20px' }}>
          <div>
            <h4 style={{ marginBottom: '15px', color: '#666' }}>Source</h4>
            <div style={{ padding: '15px', backgroundColor: '#f5f5f5', borderRadius: '4px' }}>
              <div style={{ marginBottom: '10px' }}>
                <strong>Provider:</strong> {migration.source.provider}
              </div>
              <div style={{ marginBottom: '10px' }}>
                <strong>Region:</strong> {migration.source.region}
              </div>
              <div>
                <strong>Bucket:</strong> {migration.source.physicalName}
              </div>
            </div>
          </div>

          <div>
            <h4 style={{ marginBottom: '15px', color: '#666' }}>Destination</h4>
            <div style={{ padding: '15px', backgroundColor: '#f5f5f5', borderRadius: '4px' }}>
              <div style={{ marginBottom: '10px' }}>
                <strong>Provider:</strong> {migration.destination.provider}
              </div>
              <div style={{ marginBottom: '10px' }}>
                <strong>Region:</strong> {migration.destination.region}
              </div>
              <div>
                <strong>Bucket:</strong> {migration.destination.physicalName}
              </div>
            </div>
          </div>
        </div>

        <div style={{ marginTop: '30px' }}>
          <h4 style={{ marginBottom: '15px', color: '#666' }}>Strategy</h4>
          <div style={{ padding: '15px', backgroundColor: '#f5f5f5', borderRadius: '4px' }}>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: '20px' }}>
              <div>
                <strong>Copy Workers:</strong> {migration.strategy.copyWorkers || 10}
              </div>
              <div>
                <strong>Sync Before Cutover:</strong> {migration.strategy.syncBeforeCutover ? 'Yes' : 'No'}
              </div>
              <div>
                <strong>Delete Source After:</strong> {migration.strategy.deleteSourceAfter ? 'Yes' : 'No'}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

export default MigrationDetails;
