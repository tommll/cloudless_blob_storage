import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useCreateMigration } from '../hooks/useMigrations';
import type { CreateMigrationRequest } from '../api/types';

function MigrationForm() {
  const navigate = useNavigate();
  const createMutation = useCreateMigration();

  const [formData, setFormData] = useState<CreateMigrationRequest>({
    name: '',
    bucketRef: { name: '' },
    source: {
      provider: 'aws',
      region: '',
      physicalName: '',
    },
    destination: {
      provider: 'aws',
      region: '',
      physicalName: '',
    },
    strategy: {
      copyWorkers: 10,
      syncBeforeCutover: true,
      deleteSourceAfter: false,
    },
  });

  const [errors, setErrors] = useState<Record<string, string>>({});

  const handleChange = (field: string, value: any) => {
    const keys = field.split('.');
    setFormData((prev) => {
      const updated = { ...prev };
      let current: any = updated;

      for (let i = 0; i < keys.length - 1; i++) {
        current = current[keys[i]];
      }
      current[keys[keys.length - 1]] = value;

      return updated;
    });

    // Clear error for this field
    if (errors[field]) {
      setErrors((prev) => {
        const newErrors = { ...prev };
        delete newErrors[field];
        return newErrors;
      });
    }
  };

  const validate = (): boolean => {
    const newErrors: Record<string, string> = {};

    if (!formData.name) newErrors.name = 'Migration name is required';
    if (!formData.bucketRef.name) newErrors['bucketRef.name'] = 'Bucket reference is required';
    if (!formData.source.provider) newErrors['source.provider'] = 'Source provider is required';
    if (!formData.source.region) newErrors['source.region'] = 'Source region is required';
    if (!formData.source.physicalName)
      newErrors['source.physicalName'] = 'Source physical bucket name is required';
    if (!formData.destination.provider)
      newErrors['destination.provider'] = 'Destination provider is required';
    if (!formData.destination.region)
      newErrors['destination.region'] = 'Destination region is required';
    if (!formData.destination.physicalName)
      newErrors['destination.physicalName'] = 'Destination physical bucket name is required';

    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!validate()) return;

    try {
      await createMutation.mutateAsync(formData);
      navigate('/');
    } catch (error: any) {
      setErrors({
        submit: error.response?.data?.message || 'Failed to create migration',
      });
    }
  };

  return (
    <div>
      <h2 style={{ marginBottom: '20px' }}>Create New Migration</h2>

      <div className="card">
        <form onSubmit={handleSubmit}>
          <div className="form-group">
            <label>Migration Name *</label>
            <input
              type="text"
              value={formData.name}
              onChange={(e) => handleChange('name', e.target.value)}
              placeholder="e.g., analytics-aws-to-azure"
            />
            {errors.name && <div className="error">{errors.name}</div>}
          </div>

          <div className="form-group">
            <label>Bucket Reference *</label>
            <input
              type="text"
              value={formData.bucketRef.name}
              onChange={(e) => handleChange('bucketRef.name', e.target.value)}
              placeholder="Logical bucket name"
            />
            {errors['bucketRef.name'] && <div className="error">{errors['bucketRef.name']}</div>}
          </div>

          <h3 style={{ marginTop: '30px', marginBottom: '15px' }}>Source Bucket</h3>

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '20px' }}>
            <div className="form-group">
              <label>Provider *</label>
              <select
                value={formData.source.provider}
                onChange={(e) => handleChange('source.provider', e.target.value)}
              >
                <option value="aws">AWS S3</option>
                <option value="azure">Azure Blob</option>
                <option value="gcp">Google Cloud Storage</option>
                <option value="minio">MinIO</option>
              </select>
              {errors['source.provider'] && <div className="error">{errors['source.provider']}</div>}
            </div>

            <div className="form-group">
              <label>Region *</label>
              <input
                type="text"
                value={formData.source.region}
                onChange={(e) => handleChange('source.region', e.target.value)}
                placeholder="e.g., us-east-1"
              />
              {errors['source.region'] && <div className="error">{errors['source.region']}</div>}
            </div>
          </div>

          <div className="form-group">
            <label>Physical Bucket Name *</label>
            <input
              type="text"
              value={formData.source.physicalName}
              onChange={(e) => handleChange('source.physicalName', e.target.value)}
              placeholder="Actual bucket name in cloud provider"
            />
            {errors['source.physicalName'] && (
              <div className="error">{errors['source.physicalName']}</div>
            )}
          </div>

          <h3 style={{ marginTop: '30px', marginBottom: '15px' }}>Destination Bucket</h3>

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '20px' }}>
            <div className="form-group">
              <label>Provider *</label>
              <select
                value={formData.destination.provider}
                onChange={(e) => handleChange('destination.provider', e.target.value)}
              >
                <option value="aws">AWS S3</option>
                <option value="azure">Azure Blob</option>
                <option value="gcp">Google Cloud Storage</option>
                <option value="minio">MinIO</option>
              </select>
              {errors['destination.provider'] && (
                <div className="error">{errors['destination.provider']}</div>
              )}
            </div>

            <div className="form-group">
              <label>Region *</label>
              <input
                type="text"
                value={formData.destination.region}
                onChange={(e) => handleChange('destination.region', e.target.value)}
                placeholder="e.g., eastus"
              />
              {errors['destination.region'] && (
                <div className="error">{errors['destination.region']}</div>
              )}
            </div>
          </div>

          <div className="form-group">
            <label>Physical Bucket Name *</label>
            <input
              type="text"
              value={formData.destination.physicalName}
              onChange={(e) => handleChange('destination.physicalName', e.target.value)}
              placeholder="Actual bucket name in cloud provider"
            />
            {errors['destination.physicalName'] && (
              <div className="error">{errors['destination.physicalName']}</div>
            )}
          </div>

          <h3 style={{ marginTop: '30px', marginBottom: '15px' }}>Migration Strategy</h3>

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: '20px' }}>
            <div className="form-group">
              <label>Copy Workers</label>
              <input
                type="number"
                value={formData.strategy?.copyWorkers || 10}
                onChange={(e) => handleChange('strategy.copyWorkers', parseInt(e.target.value))}
                min="1"
                max="100"
              />
              <small style={{ color: '#666', fontSize: '12px' }}>
                Number of parallel workers (1-100)
              </small>
            </div>

            <div className="form-group">
              <label style={{ display: 'flex', alignItems: 'center' }}>
                <input
                  type="checkbox"
                  checked={formData.strategy?.syncBeforeCutover || false}
                  onChange={(e) => handleChange('strategy.syncBeforeCutover', e.target.checked)}
                  style={{ width: 'auto', marginRight: '8px' }}
                />
                Sync Before Cutover
              </label>
              <small style={{ color: '#666', fontSize: '12px' }}>
                Perform final sync before switching
              </small>
            </div>

            <div className="form-group">
              <label style={{ display: 'flex', alignItems: 'center' }}>
                <input
                  type="checkbox"
                  checked={formData.strategy?.deleteSourceAfter || false}
                  onChange={(e) => handleChange('strategy.deleteSourceAfter', e.target.checked)}
                  style={{ width: 'auto', marginRight: '8px' }}
                />
                Delete Source After
              </label>
              <small style={{ color: '#666', fontSize: '12px' }}>
                Delete source bucket after migration
              </small>
            </div>
          </div>

          {errors.submit && (
            <div className="error" style={{ marginTop: '20px', padding: '10px', backgroundColor: '#ffebee', borderRadius: '4px' }}>
              {errors.submit}
            </div>
          )}

          <div style={{ display: 'flex', gap: '10px', marginTop: '30px' }}>
            <button
              type="submit"
              className="button button-primary"
              disabled={createMutation.isPending}
            >
              {createMutation.isPending ? 'Creating...' : 'Create Migration'}
            </button>
            <button
              type="button"
              className="button button-secondary"
              onClick={() => navigate('/')}
            >
              Cancel
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

export default MigrationForm;
