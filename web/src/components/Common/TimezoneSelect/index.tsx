import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';
import Select from 'react-select';

const messages = defineMessages('components.Common.TimezoneSelect', {
  placeholder: 'Select a timezone',
});

interface TimezoneSelectProps {
  inputId: string;
  value: string;
  onChange: (value: string) => void;
}

/** Searchable list of the standard IANA time zones. */
const TimezoneSelect = ({ inputId, value, onChange }: TimezoneSelectProps) => {
  const intl = useIntl();
  // The browser's list leaves out UTC, and a saved value may be an older alias
  // (e.g. Asia/Calcutta) that isn't in it either.
  const zones = new Set(['UTC', ...Intl.supportedValuesOf('timeZone')]);
  if (value) {
    zones.add(value);
  }
  const options = Array.from(zones, (zone) => ({ value: zone, label: zone }));

  return (
    <Select
      inputId={inputId}
      instanceId={inputId}
      className="react-select-container"
      classNamePrefix="react-select"
      placeholder={intl.formatMessage(messages.placeholder)}
      options={options}
      value={options.find((option) => option.value === value) ?? null}
      onChange={(option) => onChange(option?.value ?? '')}
      isClearable
    />
  );
};

export default TimezoneSelect;
