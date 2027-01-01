import { ConfigProvider } from 'antd';
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { keys } from '@/api/queryKeys';
import NodesPage from '@/pages/nodes/NodesPage';
import { HttpUtil, Msg } from '@/utils';
import type { NodeRecord } from '@/schemas/node';
import { makeTestQueryClient, renderWithProviders } from './test-utils';

const state = vi.hoisted(() => ({
  nodes: [] as NodeRecord[],
  refetch: vi.fn(),
}));

vi.mock('@/api/queries/useNodesQuery', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api/queries/useNodesQuery')>()),
  useNodeOverviewQuery: () => ({
    nodes: state.nodes,
    loading: false,
    fetched: true,
    fetchError: '',
    refetch: state.refetch,
  }),
}));
vi.mock('@/pages/nodes/NodeFormModal', () => ({ default: () => null }));
vi.mock('@/layouts/AppSidebar', () => ({ default: () => null }));

const mixedFleet: NodeRecord[] = [
  {
    id: 1,
    name: 'stable-behind',
    guid: 'g1',
    enable: true,
    status: 'online',
    panelVersion: '3.13.5-oidc.9',
  },
  {
    id: 2,
    name: 'stable-ahead',
    guid: 'g2',
    enable: true,
    status: 'online',
    panelVersion: '3.13.5-oidc.11',
  },
  {
    id: 3,
    name: 'dev-behind',
    guid: 'g3',
    enable: true,
    status: 'online',
    panelVersion: 'dev+11111111',
  },
  {
    id: 4,
    name: 'dev-current',
    guid: 'g4',
    enable: true,
    status: 'online',
    panelVersion: 'dev+22222222',
  },
  {
    id: 5,
    name: 'third-party',
    guid: 'g5',
    enable: true,
    status: 'online',
    panelVersion: 'custom-1.0',
  },
  {
    id: 8,
    name: 'historic-340',
    guid: 'g9',
    enable: true,
    status: 'online',
    panelVersion: '3.4.0',
  },
  {
    id: 6,
    name: 'disabled-stable',
    guid: 'g6',
    enable: false,
    status: 'online',
    panelVersion: '3.13.5-oidc.9',
  },
  {
    id: 7,
    name: 'offline-dev',
    guid: 'g7',
    enable: true,
    status: 'offline',
    panelVersion: 'dev+11111111',
  },
  {
    id: 0,
    name: 'sub-node',
    guid: 'g8',
    transitive: true,
    enable: true,
    status: 'online',
    panelVersion: '3.13.5-oidc.9',
  },
];

beforeEach(() => {
  state.nodes = mixedFleet;
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('nodes page channel-preserving panel updates', () => {
  it('checks stable once, compares fork revisions and never changes channel', async () => {
    const get = vi.spyOn(HttpUtil, 'get').mockImplementation(async (url: string) => {
      if (url === '/panel/api/server/getPanelUpdateInfo?channel=stable') {
        return new Msg(true, '', { channel: 'stable', latestVersion: 'v3.13.5-oidc.10' });
      }
      return new Msg(true, '', {});
    });
    const post = vi
      .spyOn(HttpUtil, 'post')
      .mockResolvedValue(new Msg(true, '', [{ id: 1, name: 'stable-behind', ok: true }]));

    renderWithProviders(
      <ConfigProvider theme={{ token: { motion: false } }}>
        <NodesPage />
      </ConfigProvider>,
    );

    // Revision 9 is behind 10, revision 11 is ahead. Dev builds are excluded.
    await waitFor(() => {
      expect(screen.getAllByRole('button', { name: 'Update available' })).toHaveLength(1);
    });

    const requestedUrls = get.mock.calls.map(([u]) => u);
    expect(
      requestedUrls.filter((u) => u === '/panel/api/server/getPanelUpdateInfo?channel=stable'),
    ).toHaveLength(1);
    expect(
      requestedUrls.filter((u) => u === '/panel/api/server/getPanelUpdateInfo?channel=dev'),
    ).toHaveLength(0);
    expect(requestedUrls).not.toContain('/panel/api/server/getPanelUpdateInfo');

    // Unsupported historic 3.4.0 and third-party rows have disabled update action with guidance tooltip and no badge.
    for (const unsupported of ['historic-340', 'third-party', 'dev-behind', 'dev-current']) {
      const row = screen.getByText(unsupported).closest('tr');
      if (!row) throw new Error(`${unsupported} row not found`);
      expect(within(row).queryByRole('button', { name: 'Update available' })).toBeNull();
      const btn = within(row).getByRole('button', {
        name: /Managed updates require a stable panel v3\.4\.1\+/,
      }) as HTMLButtonElement;
      expect(btn.disabled).toBe(true);
    }

    const row = screen.getByText('stable-behind').closest('tr');
    if (!row) throw new Error('stable-behind row not found');
    fireEvent.click(within(row).getByRole('button', { name: 'Update available' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByRole('radio')).toBeNull();

    fireEvent.click(within(dialog).getByRole('button', { name: 'Update' }));
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
    expect(post).toHaveBeenCalledWith(
      '/panel/api/nodes/updatePanel',
      { ids: [1], channel: 'preserve' },
      { headers: { 'Content-Type': 'application/json' } },
    );
  });

  it('filters mixed selection and rechecks the live channel before bulk updates', async () => {
    vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(true, '', {}));
    const post = vi
      .spyOn(HttpUtil, 'post')
      .mockResolvedValue(new Msg(true, '', [{ id: 1, name: 'stable-behind', ok: true }]));

    renderWithProviders(
      <ConfigProvider theme={{ token: { motion: false } }}>
        <NodesPage />
      </ConfigProvider>,
    );

    // Select a mixed set including unsupported 3.4.0, disabled, and offline rows; only supported online enabled direct nodes are sent.
    for (const name of [
      'stable-behind',
      'dev-behind',
      'historic-340',
      'disabled-stable',
      'offline-dev',
    ]) {
      const row = screen.getByText(name).closest('tr');
      if (!row) throw new Error(`${name} row not found`);
      fireEvent.click(within(row).getByRole('checkbox'));
    }

    fireEvent.click(screen.getByRole('button', { name: /Update Selected/ }));
    const dialog = await screen.findByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Update' }));

    await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
    expect(post).toHaveBeenLastCalledWith(
      '/panel/api/nodes/updatePanel',
      { ids: [1], channel: 'preserve' },
      { headers: { 'Content-Type': 'application/json' } },
    );
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());

    expect(post).toHaveBeenCalledTimes(1);
  });

  it.each([
    { channel: 'dev', latestVersion: 'v3.13.5-oidc.10' },
    { channel: 'stable', latestVersion: '' },
    null,
  ])('does not advertise an update on invalid metadata %j', async (metadata) => {
    const get = vi.spyOn(HttpUtil, 'get').mockResolvedValue(new Msg(!!metadata, '', metadata));
    const queryClient = makeTestQueryClient();
    renderWithProviders(<NodesPage />, { queryClient });
    await waitFor(() => expect(get).toHaveBeenCalled());
    await waitFor(() => expect(queryClient.isFetching()).toBe(0));
    expect(screen.queryByRole('button', { name: 'Update available' })).toBeNull();
    expect(screen.getByText('stable-behind')).toBeTruthy();
  });

  // Every node action refreshes all node queries, and a lookup asks GitHub each time.
  it('leaves the release lookup alone when the nodes are refreshed, and keeps its last answer', async () => {
    let answers = true;
    const get = vi.spyOn(HttpUtil, 'get').mockImplementation(async (url: string) => {
      if (!url.startsWith('/panel/api/server/getPanelUpdateInfo')) return new Msg(true, '', {});
      const channel = new URLSearchParams(url.split('?')[1]).get('channel');
      return answers
        ? new Msg(true, '', {
            channel,
            latestVersion: 'v3.13.5-oidc.10',
          })
        : new Msg(false, 'unavailable', null);
    });
    const lookups = () =>
      get.mock.calls.filter(([url]) => url.startsWith('/panel/api/server/getPanelUpdateInfo'))
        .length;
    const queryClient = makeTestQueryClient();
    renderWithProviders(<NodesPage />, { queryClient });
    const badges = () => screen.getAllByRole('button', { name: 'Update available' }).length;
    await waitFor(() => expect(badges()).toBe(1));
    expect(lookups()).toBe(1);

    answers = false;
    await act(() => queryClient.invalidateQueries({ queryKey: keys.nodes.root() }));
    expect(lookups()).toBe(1);

    await act(() => queryClient.invalidateQueries());
    expect(lookups()).toBe(2);
    expect(badges()).toBe(1);
  });
});
