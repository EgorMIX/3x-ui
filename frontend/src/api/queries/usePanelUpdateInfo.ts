import { useQuery } from '@tanstack/react-query';

import { keys } from '@/api/queryKeys';
import { HttpUtil } from '@/utils';

export interface PanelUpdateInfo {
  currentVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
  dockerImage?: boolean;
}

const unknown: PanelUpdateInfo = { currentVersion: '', latestVersion: '', updateAvailable: false };

export function usePanelUpdateInfo() {
  const { data, isFetching, isError, refetch } = useQuery({
    queryKey: keys.server.panelUpdateInfo(),
    queryFn: async () => {
      const msg = await HttpUtil.get<PanelUpdateInfo>(
        '/panel/api/server/getPanelUpdateInfo',
        undefined,
        { silent: true, timeout: 12000 },
      );
      if (
        !msg?.success ||
        !msg.obj?.latestVersion?.trim() ||
        typeof msg.obj.updateAvailable !== 'boolean'
      ) {
        throw new Error('Panel update check failed');
      }
      return msg.obj;
    },
    staleTime: 5 * 60 * 1000,
    retry: false,
  });
  return {
    info: isError || isFetching || !data ? unknown : data,
    checking: isFetching,
    retry: () => void refetch(),
  };
}
