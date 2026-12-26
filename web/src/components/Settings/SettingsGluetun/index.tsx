import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import TimezoneSelect from '@app/components/Common/TimezoneSelect';
import DownloaderControls from '@app/components/DownloaderControls';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import CountrySelect, { providerCountries } from './CountrySelect';

const messages = defineMessages('components.Settings.SettingsGluetun', {
  gluetun: 'Gluetun',
  gluetunSettings: 'Gluetun (VPN) Settings',
  gluetunSettingsDescription:
    'Configure the VPN gluetun connects through. qBittorrent routes all of its traffic through this VPN. Saved values are written to .env for docker-compose.',
  vpnServiceProvider: 'VPN Service Provider',
  vpnType: 'VPN Type',
  openvpnUser: 'OpenVPN Username',
  openvpnPassword: 'OpenVPN Password',
  wireguardPrivateKey: 'WireGuard Private Key',
  wireguardAddresses: 'WireGuard Addresses',
  wireguardPresharedKey: 'WireGuard Preshared Key (optional)',
  wireguardPublicKey: 'WireGuard Public Key (optional)',
  wireguardEndpointIp: 'WireGuard Endpoint IP (optional)',
  wireguardEndpointPort: 'WireGuard Endpoint Port (optional)',
  serverCountries: 'Server Countries (optional)',
  anyCountry: 'Any country',
  firewall: 'Firewall',
  firewallOn: 'On (recommended)',
  firewallOff: 'Off',
  tz: 'Timezone',
  logLevel: 'Log Level',
  saveSuccess: 'Gluetun settings saved',
  saveFailure: 'Failed to save gluetun settings',
});

// Not an exhaustive list of every provider gluetun supports — the common
// ones, named as gluetun's own VPN_SERVICE_PROVIDER expects them. See
// https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers
const PROVIDERS = [
  'custom',
  'cyberghost',
  'expressvpn',
  'fastestvpn',
  'hidemyass',
  'ipvanish',
  'ivpn',
  'mullvad',
  'nordvpn',
  'perfect privacy',
  'privado',
  'private internet access',
  'privatevpn',
  'protonvpn',
  'purevpn',
  'surfshark',
  'torguard',
  'vyprvpn',
  'windscribe',
];

const LOG_LEVELS = ['debug', 'info', 'warn', 'error'];

interface GluetunSettings {
  vpnServiceProvider: string;
  vpnType: 'openvpn' | 'wireguard';
  openvpnUser: string;
  openvpnPassword: string;
  wireguardPrivateKey: string;
  wireguardAddresses: string;
  wireguardPresharedKey: string;
  wireguardPublicKey: string;
  wireguardEndpointIp: string;
  wireguardEndpointPort: string;
  serverCountries: string;
  firewall: string;
  tz: string;
  logLevel: string;
}

const defaultValues: GluetunSettings = {
  vpnServiceProvider: '',
  vpnType: 'openvpn',
  openvpnUser: '',
  openvpnPassword: '',
  wireguardPrivateKey: '',
  wireguardAddresses: '',
  wireguardPresharedKey: '',
  wireguardPublicKey: '',
  wireguardEndpointIp: '',
  wireguardEndpointPort: '',
  serverCountries: '',
  firewall: 'on',
  tz: '',
  logLevel: 'info',
};

const SettingsGluetun = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<GluetunSettings>('/api/v1/settings/gluetun');

  if (!data) {
    return <LoadingSpinner />;
  }

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.gluetun)} />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.gluetunSettings)}</h3>
        <p className="description">
          {intl.formatMessage(messages.gluetunSettingsDescription)}
        </p>
      </div>

      <DownloaderControls service="gluetun" />

      <div className="section">
        <Formik
          initialValues={data}
          onSubmit={async (values) => {
            try {
              await axios.post('/api/v1/settings/gluetun', values);
              await mutate(values, false);
              addToast(intl.formatMessage(messages.saveSuccess), {
                appearance: 'success',
                autoDismiss: true,
              });
            } catch {
              addToast(intl.formatMessage(messages.saveFailure), {
                appearance: 'error',
                autoDismiss: true,
              });
            }
          }}
        >
          {({ isSubmitting, values, setFieldValue }) => (
            <Form className="section">
              <div className="form-row">
                <label htmlFor="vpnServiceProvider" className="text-label">
                  {intl.formatMessage(messages.vpnServiceProvider)}
                </label>
                <div className="form-input-area">
                  <Field as="select" id="vpnServiceProvider" name="vpnServiceProvider">
                    <option value="">—</option>
                    {PROVIDERS.map((provider) => (
                      <option key={provider} value={provider}>
                        {provider}
                      </option>
                    ))}
                  </Field>
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="vpnType" className="text-label">
                  {intl.formatMessage(messages.vpnType)}
                </label>
                <div className="form-input-area">
                  <Field as="select" id="vpnType" name="vpnType">
                    <option value="openvpn">OpenVPN</option>
                    <option value="wireguard">WireGuard</option>
                  </Field>
                </div>
              </div>

              {values.vpnType === 'openvpn' && (
                <>
                  <div className="form-row">
                    <label htmlFor="openvpnUser" className="text-label">
                      {intl.formatMessage(messages.openvpnUser)}
                    </label>
                    <div className="form-input-area">
                      <Field type="text" id="openvpnUser" name="openvpnUser" />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="openvpnPassword" className="text-label">
                      {intl.formatMessage(messages.openvpnPassword)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="password"
                        id="openvpnPassword"
                        name="openvpnPassword"
                        autoComplete="new-password"
                      />
                    </div>
                  </div>
                </>
              )}

              {values.vpnType === 'wireguard' && (
                <>
                  <div className="form-row">
                    <label htmlFor="wireguardPrivateKey" className="text-label">
                      {intl.formatMessage(messages.wireguardPrivateKey)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="password"
                        id="wireguardPrivateKey"
                        name="wireguardPrivateKey"
                        autoComplete="new-password"
                      />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="wireguardAddresses" className="text-label">
                      {intl.formatMessage(messages.wireguardAddresses)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="text"
                        id="wireguardAddresses"
                        name="wireguardAddresses"
                        placeholder="10.x.x.x/32"
                      />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="wireguardPresharedKey" className="text-label">
                      {intl.formatMessage(messages.wireguardPresharedKey)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="password"
                        id="wireguardPresharedKey"
                        name="wireguardPresharedKey"
                        autoComplete="new-password"
                      />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="wireguardPublicKey" className="text-label">
                      {intl.formatMessage(messages.wireguardPublicKey)}
                    </label>
                    <div className="form-input-area">
                      <Field type="text" id="wireguardPublicKey" name="wireguardPublicKey" />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="wireguardEndpointIp" className="text-label">
                      {intl.formatMessage(messages.wireguardEndpointIp)}
                    </label>
                    <div className="form-input-area">
                      <Field type="text" id="wireguardEndpointIp" name="wireguardEndpointIp" />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="wireguardEndpointPort" className="text-label">
                      {intl.formatMessage(messages.wireguardEndpointPort)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="text"
                        inputMode="numeric"
                        id="wireguardEndpointPort"
                        name="wireguardEndpointPort"
                        className="short"
                      />
                    </div>
                  </div>
                </>
              )}

              <div className="form-row">
                <label htmlFor="serverCountries" className="text-label">
                  {intl.formatMessage(messages.serverCountries)}
                </label>
                <div className="form-input-area">
                  {providerCountries(values.vpnServiceProvider) ? (
                    <CountrySelect
                      inputId="serverCountries"
                      countries={
                        providerCountries(values.vpnServiceProvider) ?? []
                      }
                      value={values.serverCountries}
                      placeholder={intl.formatMessage(messages.anyCountry)}
                      onChange={(v) => setFieldValue('serverCountries', v)}
                    />
                  ) : (
                    // No country list for this provider (or none chosen).
                    <Field
                      type="text"
                      id="serverCountries"
                      name="serverCountries"
                      placeholder="Netherlands,Switzerland"
                    />
                  )}
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="firewall" className="text-label">
                  {intl.formatMessage(messages.firewall)}
                </label>
                <div className="form-input-area">
                  <Field as="select" id="firewall" name="firewall">
                    <option value="on">{intl.formatMessage(messages.firewallOn)}</option>
                    <option value="off">{intl.formatMessage(messages.firewallOff)}</option>
                  </Field>
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="tz" className="text-label">
                  {intl.formatMessage(messages.tz)}
                </label>
                <div className="form-input-area">
                  <TimezoneSelect
                    inputId="tz"
                    value={values.tz}
                    onChange={(v) => setFieldValue('tz', v)}
                  />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="logLevel" className="text-label">
                  {intl.formatMessage(messages.logLevel)}
                </label>
                <div className="form-input-area">
                  <Field as="select" id="logLevel" name="logLevel">
                    {LOG_LEVELS.map((level) => (
                      <option key={level} value={level}>
                        {level}
                      </option>
                    ))}
                  </Field>
                </div>
              </div>

              <div className="actions">
                <div className="flex justify-end">
                  <span className="ml-3 inline-flex rounded-md shadow-sm">
                    <Button buttonType="primary" type="submit" disabled={isSubmitting}>
                      <ArrowDownOnSquareIcon />
                      <span>
                        {isSubmitting
                          ? intl.formatMessage(globalMessages.saving)
                          : intl.formatMessage(globalMessages.save)}
                      </span>
                    </Button>
                  </span>
                </div>
              </div>
            </Form>
          )}
        </Formik>
      </div>
    </>
  );
};

export default SettingsGluetun;
