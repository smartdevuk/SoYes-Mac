# Third-party components

The SoYes source is available under the [MIT licence](../LICENSE). Each library, font and piece of artwork retains its own terms. See [NOTICES.txt](../NOTICES.txt) for the distribution notices. The SoYes name and artwork are used to identify this project. Music, podcasts, radio and other media accessed using the app are not included in that licence.

## Desktop video sync

SoYes uses the [LAME MP3 encoder](https://lame.sourceforge.io/) through [@breezystack/lamejs 1.2.7](https://www.npmjs.com/package/@breezystack/lamejs/v/1.2.7) under the [LGPL](LGPL-3.0.txt). The [GPL text](GPL-3.0.txt) accompanies it. The source archive alongside this file contains the upstream [source and build scripts at the npm revision](https://github.com/gideonstele/lamejs/tree/1fb0ef5fa177413107e2e107d054a9b994e3f79c). Only the sample audio and separate worker example have been omitted.

The build includes the unmodified `dist/lamejs.iife.js` as a standalone file. It loads only when the video player connects a soundtrack. You may modify, replace and debug it. To relink with a compatible version, run `npm ci` in the SoYes checkout, replace `node_modules/@breezystack/lamejs/dist/lamejs.iife.js` with your version and follow the packaging instructions in the project. To rebuild upstream from the archive, extract it, use pnpm to install its locked dependencies and run `pnpm build` in the extracted directory. No vendor signing key is needed to build and run your own copy.
