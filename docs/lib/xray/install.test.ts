import { describe, it, expect } from 'vitest';
import {
  buildScriptCommand,
  buildDockerRun,
  buildDockerCompose,
  type InstallOptions,
} from './install';

const base: InstallOptions = {
  method: 'script',
  version: '',
  enableFail2ban: true,
  panelPort: '',
  webBasePath: '',
};

describe('buildScriptCommand', () => {
  it('uses the fork installer for the latest version', () => {
    expect(buildScriptCommand(base)).toBe(
      'bash <(curl -Ls https://raw.githubusercontent.com/EgorMIX/3x-ui/main/install.sh)',
    );
  });

  it('pins a specific version by passing the tag to fork installer', () => {
    const cmd = buildScriptCommand({ ...base, version: 'v3.13.5-oidc.1' });
    expect(cmd).toBe(
      'bash <(curl -Ls https://raw.githubusercontent.com/EgorMIX/3x-ui/main/install.sh) v3.13.5-oidc.1',
    );
  });

  it.each(['dev-latest', 'v3.13.5', 'v3.13.5-oidc.0', 'v3.13.5-oidc.1 extra'])(
    'rejects unsupported version %s',
    (version) => {
      expect(buildScriptCommand({ ...base, version })).toBe('');
    },
  );
});

describe('buildDockerRun', () => {
  it('reflects fail2ban, port, and base path options', () => {
    const cmd = buildDockerRun({
      ...base,
      enableFail2ban: false,
      panelPort: '8443',
      webBasePath: '/panel',
    });
    expect(cmd).toContain('XUI_ENABLE_FAIL2BAN=false');
    expect(cmd).toContain('XUI_PORT=8443');
    expect(cmd).toContain('XUI_INIT_WEB_BASE_PATH=/panel');
    expect(cmd).toContain('docker build -t 3x-ui-oidc:local . && docker run -d');
    expect(cmd).not.toContain('NET_ADMIN');
    expect(cmd.trim().endsWith('3x-ui-oidc:local')).toBe(true);
    expect(cmd).toContain('-v "$PWD/db:/etc/x-ui"');
  });

  it('omits unset port and path', () => {
    const cmd = buildDockerRun(base);
    expect(cmd).toContain('--cap-add=NET_ADMIN --cap-add=NET_RAW');
    expect(cmd).not.toContain('XUI_PORT');
    expect(cmd).not.toContain('XUI_INIT_WEB_BASE_PATH');
  });
});

describe('buildDockerCompose', () => {
  it('builds Compose from the local checkout with persistent volumes', () => {
    const yaml = buildDockerCompose({ ...base, panelPort: '2096' });
    expect(yaml).toContain('build: .');
    expect(yaml).toContain('- NET_ADMIN');
    expect(yaml).toContain('- NET_RAW');
    expect(yaml).not.toContain('ghcr.io');
    expect(yaml).toContain('network_mode: host');
    expect(yaml).toContain("XUI_PORT: '2096'");
    expect(yaml).toContain('- ./db/:/etc/x-ui/');
  });
});

it('omits unsupported Docker values from both outputs', () => {
  for (const options of [
    { ...base, panelPort: '65536' },
    { ...base, webBasePath: 'missing slash' },
  ]) {
    expect(buildDockerCompose(options)).toBe('');
    expect(buildDockerRun(options)).toBe('');
  }
  expect(buildDockerCompose({ ...base, enableFail2ban: false })).not.toContain('cap_add');
});
