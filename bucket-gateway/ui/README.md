# Migration Manager UI

A React-based web interface for managing zero-downtime cloud migrations in Cloudless Blob.

## Features

- **Migration List**: View all migrations with real-time status updates
- **Create Migration**: Interactive form to set up new migrations
- **Migration Details**: Track progress with visual indicators and phase timelines
- **Pause/Resume**: Control migration execution
- **Real-time Progress**: Auto-refreshing progress bars and statistics

## Development

### Prerequisites

- Node.js 18+ and npm
- Running bucket-gateway with Kubernetes access

### Setup

```bash
# Install dependencies
cd bucket-gateway/ui
npm install

# Start development server
npm run dev
```

The dev server will start on http://localhost:3000 and proxy API requests to http://localhost:8083.

### Running bucket-gateway locally

In a separate terminal:

```bash
cd bucket-gateway
export KUBECONFIG=~/.kube/config
go run main.go handler.go routing.go auth.go observability.go cloud.go api/*.go
```

## Production Build

```bash
# Build for production
npm run build

# Output will be in ./dist directory
```

The production build is automatically served by bucket-gateway at `/ui` when running in Kubernetes.

## Technology Stack

- **React 18** - UI framework
- **TypeScript** - Type safety
- **Vite** - Build tool and dev server
- **React Query** - Server state management with automatic polling
- **React Router** - Client-side routing
- **Axios** - HTTP client

## Project Structure

```
src/
├── api/
│   ├── client.ts         - API client functions
│   └── types.ts          - TypeScript interfaces
├── components/
│   ├── MigrationList.tsx     - List view with table
│   ├── MigrationForm.tsx     - Create migration form
│   └── MigrationDetails.tsx  - Progress tracking view
├── hooks/
│   └── useMigrations.ts  - React Query hooks
├── App.tsx               - Main app component
├── main.tsx              - Entry point
└── index.css             - Global styles
```

## API Integration

The UI communicates with the bucket-gateway REST API at `/api/v1/migrations`:

- `GET /api/v1/migrations` - List all migrations
- `POST /api/v1/migrations` - Create new migration
- `GET /api/v1/migrations/:name` - Get migration details
- `DELETE /api/v1/migrations/:name` - Delete migration
- `PATCH /api/v1/migrations/:name` - Update migration (pause/resume)

## Real-time Updates

The UI uses HTTP polling via React Query:
- Migration list refreshes every 3 seconds
- Migration details refresh every 2 seconds
- Polling stops when migrations are completed or failed

## Usage

### Creating a Migration

1. Click "Create Migration" button
2. Fill in the form:
   - **Name**: Unique identifier for the migration
   - **Bucket Reference**: Logical bucket name
   - **Source**: Provider, region, and physical bucket name
   - **Destination**: Target provider, region, and bucket name
   - **Strategy**: Workers, sync options, deletion preferences
3. Click "Create Migration"

### Monitoring Progress

1. Click on a migration in the list to view details
2. Track progress through four phases:
   - **Copying**: Bulk data transfer
   - **Syncing**: Delta synchronization
   - **Cutover**: Routing switch
   - **Completed**: Migration finished
3. View real-time statistics:
   - Objects copied / total
   - Bytes transferred
   - Estimated time remaining

### Controlling Migrations

- **Pause**: Stop migration temporarily
- **Resume**: Continue paused migration
- **Delete**: Remove migration (use with caution)

## Deployment

The UI is deployed as part of the bucket-gateway service:

```bash
# Build Docker image (includes UI)
docker build -t bucket-gateway:latest .

# Deploy to Kubernetes
kubectl apply -f deployments/kubernetes/gateway-deployment.yaml

# Access via port-forward
kubectl port-forward svc/bucket-gateway 8080:80 -n cloudless-blob

# UI available at: http://localhost:8080/ui
```

## Troubleshooting

### API Connection Issues

If the UI can't connect to the API:

1. Check that bucket-gateway is running
2. Verify KUBECONFIG is set correctly
3. Ensure RBAC permissions are applied:
   ```bash
   kubectl apply -f deployments/kubernetes/gateway-rbac.yaml
   ```

### Build Errors

```bash
# Clear node_modules and reinstall
rm -rf node_modules package-lock.json
npm install

# Clear Vite cache
rm -rf .vite
```

### No Migrations Showing

1. Verify migrations exist: `kubectl get migrations`
2. Check browser console for API errors
3. Verify bucket-gateway logs for errors

## Development Tips

- Use React DevTools for debugging
- Check Network tab for API request/response details
- Hot module replacement (HMR) works automatically in dev mode
- TypeScript errors will show in terminal and browser
