// Trimmed from upstream: no InteractionProvider/context is wired up yet, so
// this always reports non-touch (hover-reveal cards). Real touch detection
// is a follow-up once more of the app shell is ported.
export const useIsTouch = (): boolean => false;
