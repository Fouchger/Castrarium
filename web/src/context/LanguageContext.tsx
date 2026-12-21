import type { AvailableLocale } from '@server/types/languages';
import React from 'react';

// Trimmed to English-only for now; full multi-locale support (Seerr ships
// ~35 languages) is tracked as follow-up work. The shape matches upstream
// so LanguagePicker's UI needs no changes once more languages are added.
export const availableLanguages = {
  en: { code: 'en', display: 'English' },
} as const;

export interface LanguageContextProps {
  locale: AvailableLocale;
  setLocale?: React.Dispatch<React.SetStateAction<AvailableLocale>>;
  children?: React.ReactNode;
}

export const LanguageContext = React.createContext<LanguageContextProps>({
  locale: 'en',
});
