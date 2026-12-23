import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  Card,
  ConfigProvider,
  Divider,
  Layout,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from 'antd';
import { CopyOutlined, LogoutOutlined } from '@ant-design/icons';

import { ClipboardManager, HttpUtil, SizeFormatter } from '@/utils';
import SubConfigsTab from '@/pages/sub/SubConfigsTab';
import SubQrButton from '@/pages/sub/SubQrButton';
import { setMessageInstance } from '@/utils/messageBus';
import { useTheme } from '@/hooks/useTheme';
import '@/pages/sub/SubPage.css';
import './CabinetPage.css';

const basePath = window.X_UI_BASE_PATH || '';

interface CabinetData {
  subId: string;
  subUrl: string;
  links: string[] | null;
  up: number;
  down: number;
  total: number;
  expiryTime: number;
  enable: boolean;
}

export default function CabinetPage() {
  const { t, i18n } = useTranslation();
  const { antdThemeConfig, isDark, isUltra } = useTheme();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [data, setData] = useState<CabinetData | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    setMessageInstance(messageApi);
  }, [messageApi]);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const msg = await HttpUtil.get<CabinetData>('/cabinet/data', undefined, {
        silent: true,
      });
      if (cancelled) return;
      if (msg.success && msg.obj) setData(msg.obj);
      setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const links = data?.links ?? [];

  const copy = useCallback(
    async (text: string, toast?: string) => {
      const ok = await ClipboardManager.copyText(text);
      if (ok) messageApi.success(toast ?? t('copied'));
    },
    [messageApi, t],
  );

  const onLogout = useCallback(async () => {
    await HttpUtil.post('/logout');
    window.location.href = basePath;
  }, []);

  const totalLabel =
    data && data.total > 0 ? SizeFormatter.sizeFormat(data.total) : t('subscription.unlimited');
  const usedLabel = data ? SizeFormatter.sizeFormat(data.up + data.down) : '';
  const expiryLabel =
    data && data.expiryTime > 0
      ? new Date(data.expiryTime).toLocaleString()
      : t('subscription.noExpiry');

  return (
    <ConfigProvider theme={antdThemeConfig} direction={i18n.dir()}>
      {messageContextHolder}
      <Layout
        className={['subscription-page', isDark && 'is-dark', isUltra && 'is-ultra']
          .filter(Boolean)
          .join(' ')}
        dir={i18n.dir()}
      >
        <Layout.Content className="sub-content">
          <Card className="sub-card">
            <div className="cabinet-header">
              <Typography.Title level={3} style={{ margin: 0 }}>
                {t('pages.cabinet.title')}
              </Typography.Title>
              <Button icon={<LogoutOutlined aria-hidden />} onClick={onLogout}>
                {t('logout')}
              </Button>
            </div>

            {loading ? (
              <div className="cabinet-loading">
                <Spin size="large" />
              </div>
            ) : !data || (!data.subUrl && links.length === 0) ? (
              <Typography.Text type="secondary">{t('pages.cabinet.empty')}</Typography.Text>
            ) : (
              <>
                <Space wrap size="large">
                  <span>
                    <Typography.Text strong>{t('subscription.status')}: </Typography.Text>
                    <Tag color={data.enable ? 'green' : 'red'}>
                      {data.enable ? t('subscription.active') : t('subscription.inactive')}
                    </Tag>
                  </span>
                  <span>
                    <Typography.Text type="secondary">
                      {t('subscription.totalQuota')}:{' '}
                    </Typography.Text>
                    <Typography.Text>
                      {usedLabel} / {totalLabel}
                    </Typography.Text>
                  </span>
                  <span>
                    <Typography.Text type="secondary">{t('subscription.expiry')}: </Typography.Text>
                    <Typography.Text>{expiryLabel}</Typography.Text>
                  </span>
                </Space>

                {data.subUrl && (
                  <>
                    <Divider>{t('subscription.tabLinks')}</Divider>
                    <div className="sub-row">
                      <Tag color="green" className="sub-row-tag">
                        SUB
                      </Tag>
                      <a
                        href={data.subUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="sub-row-title"
                        dir="ltr"
                        title={data.subUrl}
                      >
                        {data.subId}
                      </a>
                      <div className="sub-row-actions">
                        <Button
                          icon={<CopyOutlined aria-hidden />}
                          onClick={() => copy(data.subUrl)}
                          aria-label={t('copy')}
                          title={t('copy')}
                        />
                        <SubQrButton
                          value={data.subUrl}
                          label={t('pages.settings.subSettings')}
                          onCopy={copy}
                        />
                      </div>
                    </div>
                  </>
                )}
                {links.length > 0 && (
                  <>
                    <Divider>{t('subscription.tabConfigs')}</Divider>
                    <SubConfigsTab links={links} onCopy={copy} />
                  </>
                )}
              </>
            )}
          </Card>
        </Layout.Content>
      </Layout>
    </ConfigProvider>
  );
}
