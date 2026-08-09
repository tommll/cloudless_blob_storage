import { useCallback, useEffect, useState } from 'react';

// The gateway exposes no ListBuckets endpoint — the routing table is only
// readable one logical name at a time. The console therefore keeps the user's
// working set of bucket names locally and validates each one against the
// gateway when it is opened.

const BUCKETS_KEY = 'cloudless-blob.buckets';

function read(): string[] {
  try {
    const raw = localStorage.getItem(BUCKETS_KEY);
    return raw ? (JSON.parse(raw) as string[]) : [];
  } catch {
    return [];
  }
}

function write(names: string[]): void {
  localStorage.setItem(BUCKETS_KEY, JSON.stringify(names));
}

export function useBuckets() {
  const [buckets, setBuckets] = useState<string[]>(read);

  useEffect(() => {
    write(buckets);
  }, [buckets]);

  const addBucket = useCallback((name: string) => {
    const trimmed = name.trim();
    if (!trimmed) return;
    setBuckets((current) => (current.includes(trimmed) ? current : [...current, trimmed].sort()));
  }, []);

  const removeBucket = useCallback((name: string) => {
    setBuckets((current) => current.filter((b) => b !== name));
  }, []);

  return { buckets, addBucket, removeBucket };
}
