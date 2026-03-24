import axios from 'axios';
import type { CreateMigrationRequest, Migration, MigrationListResponse, PatchMigrationRequest } from './types';

const API_BASE_URL = import.meta.env.VITE_API_URL || '/api/v1';

export const migrationApi = {
  list: async (): Promise<MigrationListResponse> => {
    const response = await axios.get(`${API_BASE_URL}/migrations`);
    return response.data;
  },

  get: async (name: string): Promise<Migration> => {
    const response = await axios.get(`${API_BASE_URL}/migrations/${name}`);
    return response.data;
  },

  create: async (data: CreateMigrationRequest): Promise<Migration> => {
    const response = await axios.post(`${API_BASE_URL}/migrations`, data);
    return response.data;
  },

  delete: async (name: string): Promise<void> => {
    await axios.delete(`${API_BASE_URL}/migrations/${name}`);
  },

  pause: async (name: string): Promise<Migration> => {
    const response = await axios.patch<Migration>(`${API_BASE_URL}/migrations/${name}`, {
      paused: true,
    } as PatchMigrationRequest);
    return response.data;
  },

  resume: async (name: string): Promise<Migration> => {
    const response = await axios.patch<Migration>(`${API_BASE_URL}/migrations/${name}`, {
      paused: false,
    } as PatchMigrationRequest);
    return response.data;
  },
};
