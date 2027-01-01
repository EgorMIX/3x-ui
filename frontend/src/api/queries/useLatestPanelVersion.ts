import { useQuery } from '@tanstack/react-query';

import { HttpUtil } from '@/utils';
import { keys } from '@/api/queryKeys';

async function fetchLatestPanelVersion() {
  const channel = 'stable';
  const msg = await HttpUtil.get<{ channel?: string; latestVersion?: string }>(
    `/panel/api/server/getPanelUpdateInfo?channel=${channel}`,
    undefined,
    { silent: true },
  );
  if (!msg.success || msg.obj?.channel !== channel || !msg.obj.latestVersion?.trim()) {
    throw new Error(msg.msg || `Failed to look up the latest ${channel} panel`);
  }
  return msg.obj.latestVersion;
}

export function useLatestPanelVersion(enabled: boolean) {
  const { data = '' } = useQuery({
    queryKey: keys.server.panelUpdateInfo('stable'),
    enabled,
    retry: false,
    queryFn: fetchLatestPanelVersion,
    staleTime: 5 * 60 * 1000,
  });
  return data;
}
