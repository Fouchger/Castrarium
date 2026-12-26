import type { DocumentContext, DocumentInitialProps } from 'next/document';
import Document, { Head, Html, Main, NextScript } from 'next/document';

import type { JSX } from 'react';

// Applies the last-used theme before the first paint, so neither the dark
// default nor a saved light or system theme flashes. See ThemeContext.
const themeScript = `(function(){var t;try{t=localStorage.getItem('theme')}catch(e){}
var d=t==='light'?false:t==='auto'?matchMedia('(prefers-color-scheme: dark)').matches:true;
document.documentElement.classList.toggle('dark',d)})()`;

class MyDocument extends Document {
  static async getInitialProps(
    ctx: DocumentContext
  ): Promise<DocumentInitialProps> {
    const initialProps = await Document.getInitialProps(ctx);

    return initialProps;
  }

  render(): JSX.Element {
    return (
      <Html suppressHydrationWarning>
        <Head />
        <body>
          <script dangerouslySetInnerHTML={{ __html: themeScript }} />
          <Main />
          <NextScript />
        </body>
      </Html>
    );
  }
}

export default MyDocument;
