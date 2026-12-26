import Select from 'react-select';
// The countries each provider offers, generated from gluetun itself with
// `gluetun format-servers -<provider> -format json`.
import serverCountries from './serverCountries.json';

export const providerCountries = (provider: string): string[] | undefined =>
  (serverCountries as Record<string, string[]>)[provider];

interface CountrySelectProps {
  inputId: string;
  countries: string[];
  /** Comma-separated, as gluetun's SERVER_COUNTRIES takes it. */
  value: string;
  placeholder: string;
  onChange: (value: string) => void;
}

const CountrySelect = ({
  inputId,
  countries,
  value,
  placeholder,
  onChange,
}: CountrySelectProps) => {
  const toOption = (country: string) => ({ value: country, label: country });
  // Gluetun ignores case, and a saved name the provider doesn't list stays
  // visible so it can be removed.
  const selected = value
    .split(',')
    .map((name) => name.trim())
    .filter(Boolean)
    .map(
      (name) =>
        countries.find((c) => c.toLowerCase() === name.toLowerCase()) ?? name
    );

  return (
    <Select
      inputId={inputId}
      instanceId={inputId}
      className="react-select-container"
      classNamePrefix="react-select"
      placeholder={placeholder}
      isMulti
      closeMenuOnSelect={false}
      options={countries.map(toOption)}
      value={selected.map(toOption)}
      onChange={(options) =>
        onChange(options.map((option) => option.value).join(','))
      }
    />
  );
};

export default CountrySelect;
