import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import CabinetPage from '@/pages/cabinet/CabinetPage';
import { HttpUtil, Msg } from '@/utils';
import { renderWithProviders } from './test-utils';

const subUrl = 'https://vpn.example.com/sub/alice';
const link = 'vless://11111111-1111-4111-8111-111111111111@h.example.com:443?type=tcp#Paris';

function renderCabinet(links: string[]) {
  vi.spyOn(HttpUtil, 'get').mockResolvedValue(
    new Msg(true, '', {
      subId: 'alice',
      subUrl,
      links,
      up: 0,
      down: 0,
      total: 0,
      expiryTime: 0,
      enable: true,
    }),
  );
  return renderWithProviders(<CabinetPage />);
}

describe('self-service cabinet', () => {
  it('keeps the subscription available without offering config actions on a limited account', async () => {
    renderCabinet([]);
    const anchor = await screen.findByRole('link');
    expect(anchor.getAttribute('href')).toBe(subUrl);
    const buttons = screen.getAllByRole('button', { name: 'QR' });
    expect(buttons).toHaveLength(1);
    fireEvent.click(buttons[0]);
    expect(await screen.findByDisplayValue(subUrl)).toBeTruthy();
  });

  it('opens the QR dialog for the selected config, separate from the subscription', async () => {
    renderCabinet([link]);
    await screen.findByText('Paris');
    const buttons = screen.getAllByRole('button', { name: 'QR' });
    expect(buttons).toHaveLength(2);
    fireEvent.click(buttons[1]);
    expect(await screen.findByDisplayValue(link)).toBeTruthy();
  });
});
