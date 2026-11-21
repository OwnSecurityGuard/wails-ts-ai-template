import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

// jsdom 不实现 matchMedia，而 next-themes 一挂载就调它（§0.8 C 实测）。
// 桩只需要满足被调用：返回一个"不是窄屏、不在深色"的快照。
if (!window.matchMedia) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }));
}

// jsdom 30 没有 ResizeObserver（interfaces.js 无导出），cmdk 内部用它做滚动定位。
// 桩只需要满足构造与被调用；appregion.js 自带 undefined 守卫，不受这个桩影响。
if (!window.ResizeObserver) {
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}

// 实测补桩（计划三 §0.3 未预判）：cmdk 选中项时还会调 Element.scrollIntoView，
// jsdom 同样没实现，冒烟用例直接 TypeError。只做存在性桩，不影响组件行为。
if (typeof Element.prototype.scrollIntoView !== "function") {
  Element.prototype.scrollIntoView = function scrollIntoView() {};
}

afterEach(cleanup);
