// Pure builders for 3x-ui install commands (script + Docker). No React/DOM.

export type InstallMethod = 'script' | 'docker';

export interface InstallOptions {
  method: InstallMethod;
  /** A release tag like `v3.13.5-oidc.1`, or empty/`latest` for the latest release. */
  version: string;
  enableFail2ban: boolean;
  panelPort: string;
  webBasePath: string;
}

const REPO_RAW = 'https://raw.githubusercontent.com/EgorMIX/3x-ui/main/install.sh';
const IMAGE = '3x-ui-oidc:local';

function isLatest(version: string): boolean {
  const v = version.trim().toLowerCase();
  return v === '' || v === 'latest';
}

export function installValidationError(options: InstallOptions): string {
  if (options.method === 'script') {
    const tag = options.version.trim();
    if (!isLatest(tag) && !/^v\d+\.\d+\.\d+-oidc\.[1-9]\d*$/.test(tag)) {
      return 'Enter a stable tag such as v3.13.5-oidc.1 or leave the field blank for the latest release.';
    }
    return '';
  }
  const port = options.panelPort.trim();
  if (port && (!/^[1-9]\d{0,4}$/.test(port) || Number(port) > 65535)) {
    return 'Enter a port between 1 and 65535.';
  }
  const path = options.webBasePath.trim();
  if (path && !/^\/[a-zA-Z0-9._~/-]*$/.test(path)) {
    return 'Start the path with / and use letters, digits, dots, slashes, tildes, underscores or hyphens.';
  }
  return '';
}

/** The fork publishes stable OIDC tags only. */
export function buildScriptCommand(options: InstallOptions): string {
  if (installValidationError({ ...options, method: 'script' })) return '';
  if (isLatest(options.version)) {
    return `bash <(curl -Ls ${REPO_RAW})`;
  }
  return `bash <(curl -Ls ${REPO_RAW}) ${options.version.trim()}`;
}

/** A `docker run` command reflecting the chosen options. */
export function buildDockerRun(options: InstallOptions): string {
  if (installValidationError({ ...options, method: 'docker' })) return '';
  const lines = [`docker build -t ${IMAGE} . && docker run -d`];
  if (options.enableFail2ban) lines.push('  --cap-add=NET_ADMIN --cap-add=NET_RAW');
  lines.push(`  -e XRAY_VMESS_AEAD_FORCED=false`);
  lines.push(`  -e XUI_ENABLE_FAIL2BAN=${options.enableFail2ban ? 'true' : 'false'}`);
  if (options.panelPort.trim()) lines.push(`  -e XUI_PORT=${options.panelPort.trim()}`);
  if (options.webBasePath.trim())
    lines.push(`  -e XUI_INIT_WEB_BASE_PATH=${options.webBasePath.trim()}`);
  lines.push(`  -v "$PWD/db:/etc/x-ui"`);
  lines.push(`  -v "$PWD/cert:/root/cert"`);
  lines.push(`  -v "$PWD/acme:/root/.acme.sh"`);
  lines.push(`  --network=host`);
  lines.push(`  --restart=unless-stopped`);
  lines.push(`  --name 3x-ui`);
  lines.push(`  ${IMAGE}`);
  return lines.join(' \\\n');
}

/** A `docker-compose.yml` reflecting the chosen options. */
export function buildDockerCompose(options: InstallOptions): string {
  if (installValidationError({ ...options, method: 'docker' })) return '';
  const env: string[] = [
    `      XRAY_VMESS_AEAD_FORCED: 'false'`,
    `      XUI_ENABLE_FAIL2BAN: '${options.enableFail2ban ? 'true' : 'false'}'`,
  ];
  if (options.panelPort.trim()) env.push(`      XUI_PORT: '${options.panelPort.trim()}'`);
  if (options.webBasePath.trim())
    env.push(`      XUI_INIT_WEB_BASE_PATH: '${options.webBasePath.trim()}'`);

  return [
    `services:`,
    `  3x-ui:`,
    `    build: .`,
    ...(options.enableFail2ban ? ['    cap_add:', '      - NET_ADMIN', '      - NET_RAW'] : []),
    `    container_name: 3x-ui`,
    `    volumes:`,
    `      - ./db/:/etc/x-ui/`,
    `      - ./cert/:/root/cert/`,
    `      - ./acme/:/root/.acme.sh/`,
    `    environment:`,
    ...env,
    `    network_mode: host`,
    `    restart: unless-stopped`,
  ].join('\n');
}
