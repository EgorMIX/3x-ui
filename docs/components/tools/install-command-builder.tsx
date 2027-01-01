'use client';

import { useState } from 'react';
import {
  buildScriptCommand,
  installValidationError,
  buildDockerRun,
  buildDockerCompose,
  type InstallMethod,
  type InstallOptions,
} from '@/lib/xray/install';
import { ToolFrame } from './tool-frame';
import { TextField, SelectField, CheckboxField } from './shared/fields';
import { OutputBlock } from './shared/output-block';

export function InstallCommandBuilder() {
  const [method, setMethod] = useState<InstallMethod>('script');
  const [version, setVersion] = useState('');
  const [enableFail2ban, setEnableFail2ban] = useState(true);
  const [panelPort, setPanelPort] = useState('');
  const [webBasePath, setWebBasePath] = useState('');

  const options: InstallOptions = {
    method,
    version,
    enableFail2ban,
    panelPort,
    webBasePath,
  };

  const error = installValidationError(options);
  return (
    <ToolFrame
      title="Install command builder"
      description="Build the exact install command for your setup. It is assembled in your browser."
    >
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <SelectField
          label="Method"
          value={method}
          onChange={(v) => setMethod(v as InstallMethod)}
          options={['script', 'docker']}
        />
        {method === 'script' ? (
          <TextField
            label="Version"
            value={version}
            onChange={setVersion}
            placeholder="latest"
            hint="Leave blank for the latest stable release or enter a tag such as v3.13.5-oidc.1."
          />
        ) : (
          <>
            <TextField
              label="Panel port"
              value={panelPort}
              onChange={setPanelPort}
              placeholder="2053"
            />
            <TextField
              label="Web base path"
              value={webBasePath}
              onChange={setWebBasePath}
              placeholder="/panel"
            />
          </>
        )}
      </div>

      {method === 'docker' && (
        <div className="mt-3">
          <p>
            Run Docker commands in the OIDC fork’s repository root. Compose builds from the local
            Dockerfile.
          </p>
          <CheckboxField
            label="Enable Fail2ban"
            checked={enableFail2ban}
            onChange={setEnableFail2ban}
          />
        </div>
      )}

      <div className="mt-4 grid grid-cols-1 gap-4">
        {error ? (
          <p role="alert">{error}</p>
        ) : method === 'script' ? (
          <OutputBlock label="Run on your server" value={buildScriptCommand(options)} />
        ) : (
          <>
            <OutputBlock label="docker run" value={buildDockerRun(options)} />
            <OutputBlock
              label="docker-compose.yml · run docker compose up -d --build"
              value={buildDockerCompose(options)}
            />
          </>
        )}
      </div>
    </ToolFrame>
  );
}
