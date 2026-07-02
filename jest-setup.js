// Jest setup provided by Grafana scaffolding
import './.config/jest-setup';

// jsdom has no canvas implementation; @grafana/ui Combobox measures option
// text via a 2D context. Provide a minimal stub so editors render in tests.
if (typeof HTMLCanvasElement !== 'undefined') {
  HTMLCanvasElement.prototype.getContext = function () {
    return {
      measureText: (text) => ({ width: (text ?? '').length * 8 }),
      font: '',
    };
  };
}

// Combobox also relies on scrollIntoView, which jsdom does not implement.
if (typeof Element !== 'undefined' && !Element.prototype.scrollIntoView) {
  Element.prototype.scrollIntoView = function () {};
}
