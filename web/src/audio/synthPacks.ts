let sharedCtx: AudioContext | null = null;

function getCtx(): AudioContext {
  if (!sharedCtx) {
    const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    sharedCtx = new AudioCtx();
  }
  if (sharedCtx.state === "suspended") {
    sharedCtx.resume().catch(() => {});
  }
  return sharedCtx;
}

function playTone(
  ctx: AudioContext,
  freq: number,
  start: number,
  dur: number,
  type: OscillatorType,
  peak: number,
  slideTo?: number,
) {
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.type = type;
  osc.frequency.setValueAtTime(freq, start);
  if (slideTo) {
    osc.frequency.exponentialRampToValueAtTime(Math.max(40, slideTo), start + dur);
  }
  gain.gain.setValueAtTime(0.0001, start);
  gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, peak), start + 0.012);
  gain.gain.exponentialRampToValueAtTime(0.0001, start + dur);
  osc.connect(gain);
  gain.connect(ctx.destination);
  osc.start(start);
  osc.stop(start + dur + 0.03);
}

function playTaiko(ctx: AudioContext, start: number, peak: number, dur = 0.28) {
  playTone(ctx, 138, start, dur, "sine", peak, 52);
  playTone(ctx, 210, start, 0.08, "triangle", peak * 0.45, 78);
}

function playNoise(ctx: AudioContext, start: number, dur: number, peak: number, freq = 1400) {
  const len = Math.max(1, Math.floor(ctx.sampleRate * dur));
  const buf = ctx.createBuffer(1, len, ctx.sampleRate);
  const ch = buf.getChannelData(0);
  for (let i = 0; i < len; i++) {
    ch[i] = (Math.random() * 2 - 1) * Math.pow(1 - i / len, 2.4);
  }
  const src = ctx.createBufferSource();
  src.buffer = buf;
  const filter = ctx.createBiquadFilter();
  filter.type = "bandpass";
  filter.frequency.value = freq;
  filter.Q.value = 1.1;
  const gain = ctx.createGain();
  gain.gain.setValueAtTime(Math.max(0.0002, peak), start);
  gain.gain.exponentialRampToValueAtTime(0.0001, start + dur);
  src.connect(filter);
  filter.connect(gain);
  gain.connect(ctx.destination);
  src.start(start);
}

/** 和风清韵合成音效（太鼓 / 拍子木 / 风铃 / 铜锣，零音频文件依赖） */
export function playSynthSlot(slot: string, volume: number) {
  const v = Math.max(0, Math.min(1, volume));
  if (v <= 0.001) return;
  const ctx = getCtx();
  const t = ctx.currentTime + 0.005;

  switch (slot) {
    case "correct":
      playTone(ctx, 659.25, t, 0.14, "triangle", 0.2 * v);
      playTone(ctx, 987.77, t + 0.07, 0.22, "sine", 0.18 * v);
      break;
    case "wrong":
      playNoise(ctx, t, 0.1, 0.16 * v, 700);
      playTone(ctx, 185, t, 0.22, "sawtooth", 0.14 * v, 110);
      break;
    case "start":
      playTaiko(ctx, t, 0.34 * v, 0.3);
      playTone(ctx, 523.25, t + 0.1, 0.18, "triangle", 0.18 * v);
      playTone(ctx, 783.99, t + 0.2, 0.34, "sine", 0.2 * v);
      break;
    case "finish":
      playTaiko(ctx, t, 0.32 * v, 0.36);
      [523.25, 659.25, 783.99, 1046.5].forEach((f, i) => {
        playTone(ctx, f, t + 0.08 + i * 0.09, 0.45, "sine", 0.16 * v);
      });
      break;
    case "combo1":
      playTaiko(ctx, t, 0.28 * v, 0.22);
      playTone(ctx, 587.33, t + 0.04, 0.26, "triangle", 0.2 * v);
      break;
    case "combo2":
      playTaiko(ctx, t, 0.3 * v, 0.24);
      playTone(ctx, 587.33, t + 0.03, 0.18, "triangle", 0.18 * v);
      playTone(ctx, 880.0, t + 0.11, 0.28, "sine", 0.2 * v);
      break;
    case "combo3":
      playTaiko(ctx, t, 0.32 * v, 0.26);
      [587.33, 739.99, 880.0].forEach((f, i) => playTone(ctx, f, t + 0.03 + i * 0.075, 0.28, "triangle", 0.18 * v));
      break;
    case "combo4":
      playTaiko(ctx, t, 0.36 * v, 0.28);
      [659.25, 783.99, 987.77, 1174.66].forEach((f, i) =>
        playTone(ctx, f, t + 0.03 + i * 0.07, 0.3, "triangle", 0.18 * v),
      );
      break;
    case "combo5":
      playTaiko(ctx, t, 0.4 * v, 0.32);
      playTaiko(ctx, t + 0.16, 0.3 * v, 0.28);
      [587.33, 739.99, 880.0, 1174.66, 1479.98].forEach((f, i) =>
        playTone(ctx, f, t + 0.03 + i * 0.065, 0.34, "triangle", 0.19 * v),
      );
      break;
    case "combo6":
      playTaiko(ctx, t, 0.46 * v, 0.52);
      playNoise(ctx, t + 0.04, 0.8, 0.18 * v, 980);
      [440, 554.37, 659.25, 880, 1108.73, 1318.51].forEach((f, i) => {
        playTone(ctx, f, t + 0.06 + i * 0.06, 0.9, "triangle", 0.16 * v);
        playTone(ctx, f * 1.5, t + 0.12 + i * 0.06, 0.75, "sine", 0.08 * v);
      });
      break;
    default:
      playTone(ctx, 740, t, 0.14, "sine", 0.18 * v);
  }
}
