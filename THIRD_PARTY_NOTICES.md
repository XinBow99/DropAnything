# Third-party notices

Smart sorting in the desktop app uses these components.

| Component | License | How it is used |
|---|---|---|
| [@mediapipe/tasks-retrieval](https://www.npmjs.com/package/@mediapipe/tasks-retrieval) 1.2.3 | Apache-2.0 | Runs the model. JavaScript and WebAssembly are embedded in the app. |
| [libheif-js](https://github.com/catdad-experiments/libheif-js) 1.23.5 (libheif, libde265) | LGPL-3.0 | Decodes HEIC photos. Embedded as a separate file that is loaded on demand; unmodified. |
| [EmbeddingGemma 2 Text Vision 440M](https://huggingface.co/litert-community/embeddinggemma-2-text-vision-440m-litert-lm) | Apache-2.0 | Downloaded by the app after the user agrees; not part of the release files. |

To use another version of libheif-js, change it in `desktop/package.json` and
rebuild the app as described in the README ("Build from source"). The license
text is in `desktop/node_modules/libheif-js/libheif-wasm/LICENSE` after
`npm ci`, and at <https://www.gnu.org/licenses/lgpl-3.0.html>.
