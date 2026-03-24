import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { migrationApi } from '../api/client';
import type { CreateMigrationRequest } from '../api/types';

export function useMigrations() {
  return useQuery({
    queryKey: ['migrations'],
    queryFn: () => migrationApi.list(),
    refetchInterval: 3000, // Poll every 3 seconds
  });
}

export function useMigration(name: string) {
  return useQuery({
    queryKey: ['migration', name],
    queryFn: () => migrationApi.get(name),
    refetchInterval: 2000, // More frequent for details view
    enabled: !!name,
  });
}

export function useCreateMigration() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: CreateMigrationRequest) => migrationApi.create(data),
    onSuccess: () => {
      // Invalidate and refetch migrations list
      queryClient.invalidateQueries({ queryKey: ['migrations'] });
    },
  });
}

export function useDeleteMigration() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (name: string) => migrationApi.delete(name),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['migrations'] });
    },
  });
}

export function usePauseMigration() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (name: string) => migrationApi.pause(name),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['migrations'] });
    },
  });
}

export function useResumeMigration() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (name: string) => migrationApi.resume(name),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['migrations'] });
    },
  });
}
