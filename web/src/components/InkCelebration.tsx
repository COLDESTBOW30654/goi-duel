import { useEffect, useRef } from "react";
import type { UltraFxState } from "../game/useBattle";

interface InkCelebrationProps {
  fx: UltraFxState;
  onDismiss: () => void;
}

/** 纯水墨弧线 + 同心墨韵涟漪 + 朱印砸落全屏特效（无 Emoji 龙） */
export function InkCelebration({ fx, onDismiss }: InkCelebrationProps) {
  const cvRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const cv = cvRef.current;
    if (!cv) return;
    const ctx = cv.getContext("2d");
    if (!ctx) return;

    const W = window.innerWidth;
    const H = window.innerHeight;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    cv.width = Math.round(W * dpr);
    cv.height = Math.round(H * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    const cx = W / 2;
    const cy = H / 2;
    const accent = fx.side === 0 ? "#1D4E7A" : "#C23B32";

    const drops = Array.from({ length: 42 }, () => {
      const a = Math.random() * Math.PI * 2;
      const spd = 160 + Math.random() * 520;
      return {
        x: cx,
        y: cy,
        vx: Math.cos(a) * spd,
        vy: Math.sin(a) * spd,
        r: 2 + Math.random() * 8,
        color: Math.random() < 0.35 ? accent : "#1C1F24",
        life: 0.7 + Math.random() * 1.1,
        age: 0,
      };
    });

    let raf = 0;
    const t0 = performance.now();
    let last = t0;

    const draw = (now: number) => {
      const t = (now - t0) / 1000;
      const dt = Math.min(0.05, (now - last) / 1000);
      last = now;

      ctx.clearRect(0, 0, W, H);

      // 展开同心墨环（3 层）
      for (let i = 0; i < 3; i++) {
        const rt = t - i * 0.16;
        if (rt <= 0 || rt > 1.8) continue;
        const p = rt / 1.8;
        const ease = 1 - Math.pow(1 - p, 3);
        const rad = 60 + ease * Math.min(W, H) * 0.62;
        ctx.save();
        ctx.beginPath();
        ctx.arc(cx, cy, rad, 0, Math.PI * 2);
        ctx.lineWidth = Math.max(1.5, 16 * (1 - p));
        ctx.strokeStyle = i === 1 ? accent : "#1C1F24";
        ctx.globalAlpha = 0.28 * (1 - p);
        ctx.stroke();
        ctx.restore();
      }

      // 毛笔弧扫
      const sweep = Math.min(1, t / 0.45);
      ctx.save();
      ctx.beginPath();
      const baseR = Math.min(W, H) * 0.34;
      ctx.arc(cx, cy, baseR, -Math.PI * 0.85, -Math.PI * 0.85 + Math.PI * 1.75 * sweep);
      ctx.lineWidth = 22 * (1 - Math.max(0, t - 2.1));
      ctx.lineCap = "round";
      ctx.strokeStyle = "rgba(28, 31, 36, 0.18)";
      ctx.stroke();
      ctx.restore();

      // 飞溅墨点
      for (const d of drops) {
        d.age += dt;
        if (d.age > d.life) continue;
        d.x += d.vx * dt;
        d.y += d.vy * dt;
        d.vx *= Math.pow(0.18, dt);
        d.vy *= Math.pow(0.18, dt);
        ctx.save();
        ctx.globalAlpha = Math.max(0, 1 - d.age / d.life) * 0.82;
        ctx.fillStyle = d.color;
        ctx.beginPath();
        ctx.arc(d.x, d.y, d.r, 0, Math.PI * 2);
        ctx.fill();
        ctx.restore();
      }

      if (t < 3.4) {
        raf = requestAnimationFrame(draw);
      }
    };

    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  }, [fx.side]);

  return (
    <div className="ink-fx" onClick={onDismiss} role="button" tabIndex={0}>
      <canvas ref={cvRef} />
      <div className="ink-fx-center">
        <div className="ink-fx-sub">六 連 達 成</div>
        <div className="ink-fx-stamp">{fx.label}</div>
        <div className={`ink-fx-side ${fx.side === 0 ? "ai" : "shu"}`}>{fx.subLabel}</div>
        <div className="ink-fx-tip">点击屏幕可跳过动画，直接进入下一题</div>
      </div>
    </div>
  );
}
