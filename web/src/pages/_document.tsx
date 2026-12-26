import type { DocumentContext, DocumentInitialProps } from 'next/document';
import Document, { Head, Html, Main, NextScript } from 'next/document';

import type { JSX } from 'react';

class MyDocument extends Document {
  static async getInitialProps(
    ctx: DocumentContext
  ): Promise<DocumentInitialProps> {
    const initialProps = await Document.getInitialProps(ctx);

    return initialProps;
  }

  render(): JSX.Element {
    return (
      <Html>
        <Head />
        <body>
          {/* ThemeEffect only applies the `dark` class inside a
              useEffect, which runs after first paint/hydration, so every
              load painted light (no class) and then flipped — worst when
              the saved/default theme is dark, which it is by default
              (#292). This blocking script applies it before paint for
              that overwhelmingly common case; ThemeEffect still corrects
              it moments later for an explicit "light" theme or an "auto"
              OS preference, which this script can't know synchronously. */}
          <script
            // eslint-disable-next-line react/no-danger
            dangerouslySetInnerHTML={{
              __html:
                "try{document.documentElement.classList.add('dark')}catch(e){}",
            }}
          />
          <Main />
          <NextScript />
        </body>
      </Html>
    );
  }
}

export default MyDocument;
