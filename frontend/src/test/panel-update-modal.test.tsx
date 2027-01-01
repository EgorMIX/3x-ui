import { fireEvent, screen } from '@testing-library/react';
import { Modal } from 'antd';
import { afterEach, describe, expect, it, vi } from 'vitest';

import PanelUpdateModal from '@/pages/index/PanelUpdateModal';
import { HttpUtil } from '@/utils';
import { renderWithProviders } from './test-utils';

let restoreUseModal = () => {};

describe('panel update modal', () => {
  afterEach(() => {
    restoreUseModal();
    restoreUseModal = () => {};
    vi.mocked(HttpUtil.post).mockReset();
  });

  function mockModalConfirm() {
    const confirm = vi.fn();
    const useModal = vi.spyOn(Modal, 'useModal').mockReturnValue([
      {
        confirm,
        error: vi.fn(),
        warning: vi.fn(),
      } as unknown as ReturnType<typeof Modal.useModal>[0],
      <span key="modal-context" />,
    ]);
    restoreUseModal = () => useModal.mockRestore();
    return confirm;
  }

  it.each([true, false])(
    'requires host updates for Docker even when updateAvailable=%s',
    (updateAvailable) => {
      const confirm = mockModalConfirm();
      const onBusy = vi.fn();
      const onClose = vi.fn();
      renderWithProviders(
        <PanelUpdateModal
          open
          checking={false}
          onRetry={vi.fn()}
          info={{
            currentVersion: '3.13.5-oidc.1',
            latestVersion: updateAvailable ? 'v3.13.5-oidc.2' : 'v3.13.5-oidc.1',
            updateAvailable,
            dockerImage: true,
          }}
          onClose={onClose}
          onBusy={onBusy}
        />,
      );
      expect(
        screen.getByText(/This panel runs from a Docker image and cannot update itself in place/),
      ).toBeTruthy();
      expect(screen.getByText(/Pull your configured image and tag/)).toBeTruthy();
      expect(screen.getByText(/rebuild for build-based Compose/)).toBeTruthy();
      expect(screen.queryByText(/This will update 3X-UI itself/)).toBeNull();
      expect(screen.getByText('v3.13.5-oidc.1')).toBeTruthy();
      if (updateAvailable) expect(screen.getByText('v3.13.5-oidc.2')).toBeTruthy();
      const button = screen.getByRole<HTMLButtonElement>('button', { name: /Update Panel/ });
      expect(button.disabled).toBe(true);
      fireEvent.click(button);
      expect(confirm).not.toHaveBeenCalled();
      expect(onBusy).not.toHaveBeenCalled();
      expect(onClose).not.toHaveBeenCalled();
      expect(HttpUtil.post).not.toHaveBeenCalled();
    },
  );

  it('offers a retry instead of reporting a failed lookup as up to date', () => {
    const onRetry = vi.fn();
    renderWithProviders(
      <PanelUpdateModal
        open
        checking={false}
        onRetry={onRetry}
        info={{ currentVersion: '3.13.0-oidc.1', latestVersion: '', updateAvailable: false }}
        onClose={vi.fn()}
        onBusy={vi.fn()}
      />,
    );
    expect(screen.queryAllByText('Panel is up to date')).toHaveLength(0);
    expect(screen.getByText('Could not check for updates')).toBeTruthy();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: /Update Panel/ }).disabled).toBe(
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(onRetry).toHaveBeenCalledOnce();
    expect(HttpUtil.post).not.toHaveBeenCalled();
  });

  it('blocks stale update actions while rechecking the version', () => {
    renderWithProviders(
      <PanelUpdateModal
        open
        checking
        onRetry={vi.fn()}
        info={{
          currentVersion: '3.13.0-oidc.1',
          latestVersion: 'v3.13.0-oidc.2',
          updateAvailable: true,
        }}
        onClose={vi.fn()}
        onBusy={vi.fn()}
      />,
    );
    expect(screen.getByRole<HTMLButtonElement>('button', { name: /Update Panel/ }).disabled).toBe(
      true,
    );
    expect(screen.getByText('Loading...')).toBeTruthy();
    expect(screen.queryByText('Could not check for updates')).toBeNull();
  });

  it('reports a confirmed current version without offering the unavailable dev channel', () => {
    renderWithProviders(
      <PanelUpdateModal
        open
        checking={false}
        onRetry={vi.fn()}
        info={{
          currentVersion: '3.13.0-oidc.2',
          latestVersion: 'v3.13.0-oidc.2',
          updateAvailable: false,
        }}
        onClose={vi.fn()}
        onBusy={vi.fn()}
      />,
    );
    expect(screen.queryByRole('switch')).toBeNull();
    expect(screen.getByText('Panel is up to date')).toBeTruthy();
  });

  it('lets the confirmation close before the update request finishes', () => {
    const confirm = mockModalConfirm();
    vi.mocked(HttpUtil.post).mockReturnValue(new Promise(() => {}));
    const onClose = vi.fn();
    const onBusy = vi.fn();
    renderWithProviders(
      <PanelUpdateModal
        open
        info={{
          currentVersion: '3.13.0-oidc.1',
          latestVersion: 'v3.13.0-oidc.2',
          updateAvailable: true,
        }}
        checking={false}
        onRetry={vi.fn()}
        onClose={onClose}
        onBusy={onBusy}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /Update Panel/ }));
    expect(confirm).toHaveBeenCalledOnce();
    const config = confirm.mock.calls[0]?.[0];
    if (!config?.onOk) throw new Error('Confirmation onOk handler was not registered');

    expect(config.onOk()).toBeUndefined();
    expect(onClose).toHaveBeenCalledOnce();
    expect(HttpUtil.post).toHaveBeenCalledWith('/panel/api/server/updatePanel');
    expect(onBusy).toHaveBeenCalledWith({
      busy: true,
      tip: 'Installation is in progress, please do not refresh this page (v3.13.0-oidc.2)',
    });
  });
});
