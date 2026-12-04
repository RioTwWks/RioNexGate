export interface User {
  id: number;
  uuid: string;
  telegram_username: string;
  telegram_id?: number | null;
  traffic_gb: number;
  used_gb: number;
  expires_at: string;
  active: boolean;
  created_at: string;
  subscription_token?: string;
  subscription_url?: string;
  entry_node_id?: number;
  exit_node_id?: number;
  /** Ordered exit countries for one subscription (primary first). */
  exit_node_ids?: number[];
}

export interface StatsPoint {
  time: string;
  bytes_up: number;
  bytes_down: number;
}

export interface TotalStats {
  total_used_gb: number;
  points: StatsPoint[];
}
