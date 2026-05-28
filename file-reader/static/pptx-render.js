/**
 * PPTX 预览渲染模块
 * 基于 pptx-preview@1.0.7（纯前端 PPTX 渲染库）
 *
 * 扩展：渲染后修复段落级 defRPr 颜色
 * 原理：pptX 库处理 run 级 rPr 颜色，但忽略段落级 defRPr。
 *       渲染完成后，从服务端 /api/pptx-html 获取颜色映射并修正。
 */
import { init as originalInit } from './pptx-preview.bundle.js';

export function init(container, options) {
    var viewer = originalInit(container, options);
    var colorMap = null;
    var colorMapPromise = null;

    // 延迟构建颜色映射（首次需要时触发）
    function ensureColorMap(filename) {
        if (colorMap) return Promise.resolve(colorMap);
        if (colorMapPromise) return colorMapPromise;
        colorMapPromise = fetch('/api/pptx-html/' + encodeURIComponent(filename))
            .then(function(r) { if (!r.ok) throw 'no color data'; return r.text(); })
            .then(function(html) {
                colorMap = {};
                var div = document.createElement('div');
                div.innerHTML = html;
                var spans = div.querySelectorAll('span[style*="color"]');
                for (var i = 0; i < spans.length; i++) {
                    var text = spans[i].textContent.trim();
                    var m = spans[i].style.color.match(/#([0-9a-fA-F]{6})/);
                    if (text && m) colorMap[text] = m[0];
                }
                return colorMap;
            })
            .catch(function() { colorMap = {}; return colorMap; });
        return colorMapPromise;
    }

    // 修复单个幻灯片内的颜色
    function fixSlide(slideEl, map) {
        if (!map) return;
        var spans = slideEl.querySelectorAll('span');
        for (var i = 0; i < spans.length; i++) {
            var s = spans[i];
            var sc = s.style.color;
            if (!sc || sc === 'initial') {
                var text = s.textContent.trim();
                if (text && map[text]) {
                    s.style.color = map[text];
                }
            }
        }
    }

    // 重写 renderNextSlide
    var origNext = viewer.renderNextSlide;
    viewer.renderNextSlide = function() {
        origNext.call(viewer);
        if (colorMap) {
            var slideEl = container.querySelector('.pptx-preview-slide-wrapper');
            if (slideEl) fixSlide(slideEl, colorMap);
        }
    };

    // 重写 renderPreSlide
    var origPrev = viewer.renderPreSlide;
    viewer.renderPreSlide = function() {
        origPrev.call(viewer);
        if (colorMap) {
            var slideEl = container.querySelector('.pptx-preview-slide-wrapper');
            if (slideEl) fixSlide(slideEl, colorMap);
        }
    };

    // 重写 preview（初次渲染后修复所有幻灯片）
    var origPreview = viewer.preview;
    viewer.preview = function(buf) {
        var filename = container.getAttribute('data-filename') || '';
        return origPreview.call(viewer, buf).then(function() {
            if (filename) {
                return ensureColorMap(filename).then(function(map) {
                    var slides = container.querySelectorAll('.pptx-preview-slide-wrapper');
                    for (var i = 0; i < slides.length; i++) fixSlide(slides[i], map);
                });
            }
        });
    };

    return viewer;
}
