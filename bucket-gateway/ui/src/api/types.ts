export interface BucketReference {
  name: string;
}

export interface BucketLocation {
  provider: string;
  region: string;
  physicalName: string;
}

export interface MigrationStrategy {
  copyWorkers?: number;
  syncBeforeCutover?: boolean;
  deleteSourceAfter?: boolean;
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
  strategy: MigrationStrategy;
  schedule?: string;
  paused: boolean;
  phase: string;
  progress: MigrationProgress;
  startTime?: string;
  completionTime?: string;
  lastSyncTime?: string;
  createdAt: string;
}

export interface MigrationListResponse {
  items: Migration[];
  total: number;
}

export interface CreateMigrationRequest {
  name: string;
  bucketRef: BucketReference;
  source: BucketLocation;
  destination: BucketLocation;
  strategy?: MigrationStrategy;
  schedule?: string;
}

export interface PatchMigrationRequest {
  paused?: boolean;
}

export interface ErrorResponse {
  error: string;
  message: string;
  details?: any;
}
