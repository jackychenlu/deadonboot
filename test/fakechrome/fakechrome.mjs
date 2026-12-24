#!/usr/bin/env node
// A stand-in for Chrome that speaks just enough of the DevTools protocol to
// run deadonboot's web tests where no browser is installed. Pages run in jsdom
// and 2D canvases are drawn by @napi-rs/canvas. It has no layout, no CSS and no
// WebGL, so a pass here does NOT prove that anything works in Chrome.
import { createCanvas } from '@napi-rs/canvas';
import { JSDOM, VirtualConsole } from 'jsdom';
import { WebSocketServer } from 'ws';

const server = new WebSocketServer({ host: '127.0.0.1', port: 0 });
server.on('listening', () => {
  process.stderr.write(`\nDevTools listening on ws://127.0.0.1:${server.address().port}/devtools/browser/fake\n`);
});
process.on('uncaughtException', (e) => process.stderr.write(`fakechrome: ${e.stack}\n`));

server.on('connection', (ws) => {
  const size = { width: 1280, height: 720 };
  let request = 0;
  const send = (msg) => ws.send(JSON.stringify(msg));
  const event = (method, params = {}) => send({ sessionId: 'page', method, params });

  // jsdom does not report its requests, so ask again for a file that failed.
  const report = async (url) => {
    const requestId = String(++request);
    event('Network.requestWillBeSent', { requestId, request: { url } });
    try {
      const { status } = await fetch(url);
      event('Network.responseReceived', { requestId, response: { url, status } });
    } catch {
      event('Network.loadingFailed', { requestId, errorText: 'net::ERR_CONNECTION_REFUSED', canceled: false });
    }
  };

  const setUp = (window) => {
    window.innerWidth = size.width;
    window.innerHeight = size.height;
    window.CanvasRenderingContext2D ??= class CanvasRenderingContext2D {};
    window.alert = (message) => event('Page.javascriptDialogOpening', { message });
    window.HTMLCanvasElement.prototype.getBoundingClientRect = function () {
      return { left: 0, top: 0, right: this.width, bottom: this.height };
    };
    window.addEventListener('error', (e) => { if (e.target.src) report(e.target.src); }, true);
  };
  let dom = new JSDOM('', { runScripts: 'dangerously', beforeParse: setUp });

  const methods = {
    'Target.createTarget': () => ({ targetId: 'target' }),
    'Target.attachToTarget': () => ({ sessionId: 'page' }),
    'Page.enable': () => ({}),
    'Runtime.enable': () => ({}),
    'Network.enable': () => ({}),
    'Log.enable': () => ({}),
    'Inspector.enable': () => ({}),
    'Emulation.setDeviceMetricsOverride': () => ({}),
    'Emulation.setFocusEmulationEnabled': () => ({}),
    'Page.handleJavaScriptDialog': () => ({}),

    'Page.navigate': async ({ url }) => {
      const virtualConsole = new VirtualConsole();
      virtualConsole.on('jsdomError', (e) => {
        if (e.type && e.type !== 'unhandled-exception') return;
        event('Runtime.exceptionThrown', {
          exceptionDetails: { text: 'Uncaught', exception: { description: String(e.cause?.stack ?? e.detail?.stack ?? e.message) } },
        });
      });
      for (const type of ['log', 'warn', 'error']) {
        virtualConsole.on(type, (...args) => event('Runtime.consoleAPICalled', { type, args: args.map((value) => ({ value: String(value) })) }));
      }
      dom = await JSDOM.fromURL(url, { runScripts: 'dangerously', resources: 'usable', pretendToBeVisual: true, virtualConsole, beforeParse: setUp });
      return { frameId: 'frame' };
    },

    'Runtime.evaluate': ({ expression }) => {
      try {
        const value = dom.window.eval(expression);
        return { result: { type: typeof value, value } };
      } catch (e) {
        return { result: {}, exceptionDetails: { text: String(e) } };
      }
    },

    'Input.dispatchKeyEvent': ({ type, key, code }) => {
      const { document, KeyboardEvent } = dom.window;
      const name = type === 'keyUp' ? 'keyup' : 'keydown';
      (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent(name, { key, code, bubbles: true }));
      return {};
    },

    // Without a layout, every point belongs to the first canvas.
    'Input.dispatchMouseEvent': ({ type, x, y, buttons }) => {
      const { document, MouseEvent } = dom.window;
      const name = { mouseMoved: 'mousemove', mousePressed: 'mousedown', mouseReleased: 'mouseup' }[type];
      (document.querySelector('canvas') ?? document.body).dispatchEvent(new MouseEvent(name, { clientX: x, clientY: y, buttons, bubbles: true }));
      return {};
    },

    'Page.captureScreenshot': ({ clip }) => {
      const { document } = dom.window;
      const out = createCanvas(clip?.width ?? size.width, clip?.height ?? size.height);
      const ctx = out.getContext('2d');
      ctx.fillStyle = document.documentElement.style.background || '#fff';
      ctx.fillRect(0, 0, out.width, out.height);
      for (const c of document.querySelectorAll('canvas')) {
        const px = c.getContext('2d').getImageData(0, 0, c.width, c.height);
        const copy = ctx.createImageData(c.width, c.height);
        copy.data.set(px.data);
        ctx.putImageData(copy, 0, 0);
      }
      return { data: out.toBuffer('image/png').toString('base64') };
    },
  };

  ws.on('message', async (raw) => {
    const { id, sessionId, method, params } = JSON.parse(raw);
    const run = methods[method];
    if (!run) return send({ id, sessionId, error: { code: -32601, message: `'${method}' wasn't found` } });
    try {
      send({ id, sessionId, result: await run(params ?? {}) });
    } catch (e) {
      send({ id, sessionId, error: { code: -32000, message: String(e.message ?? e) } });
    }
  });
});
