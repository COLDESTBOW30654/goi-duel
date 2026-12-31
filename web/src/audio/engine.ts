import type { BgmTrack, SfxPack } from "../types";
import { playSynthSlot } from "./synthPacks";

export type SpeakSource = "local" | "system" | "none" | "";

export class AudioEngine {
  private bgmAudio: HTMLAudioElement | null = null;
  private bgmTracks: BgmTrack[] = [];
  private bgmIndex = 0;
  private bgmEnabled = true;
  private bgmVol = 0.26;
  private bgmDucking = true;
  private bgmDucked = false;

  private sfxEnabled = true;
  private sfxVol = 0.85;
  private activePack: SfxPack | null = null;
  private sfxCache = new Map<string, HTMLAudioElement>();

  private speakGen = 0;
  private speakTimer: number | null = null;
  private speakGuard: number | null = null;
  private wordAudio: HTMLAudioElement | null = null;
  private jpVoices: SpeechSynthesisVoice[] = [];
  private onSpeakSource?: (src: SpeakSource) => void;

  constructor() {
    this.refreshVoices();
    if (typeof window !== "undefined" && "speechSynthesis" in window) {
      window.speechSynthesis.onvoiceschanged = () => this.refreshVoices();
    }
  }

  public setSpeakSourceListener(fn: (src: SpeakSource) => void) {
    this.onSpeakSource = fn;
  }

  public hasSystemJpVoice(): boolean {
    return this.jpVoices.length > 0;
  }

  private refreshVoices() {
    try {
      if ("speechSynthesis" in window) {
        this.jpVoices = (window.speechSynthesis.getVoices() || []).filter((v) => /^ja/i.test(v.lang));
      }
    } catch {
      this.jpVoices = [];
    }
  }

  public syncBgmSettings(enabled: boolean, vol: number, ducking: boolean) {
    this.bgmEnabled = enabled;
    this.bgmVol = Math.max(0, Math.min(1, vol));
    this.bgmDucking = ducking;
    if (enabled && this.bgmTracks.length > 0 && (!this.bgmAudio || !this.bgmAudio.src)) {
      this.loadBgmAt(this.bgmIndex, true);
      return;
    }
    if (this.bgmAudio) {
      this.bgmAudio.volume = this.currentBgmVol();
      if (enabled && this.bgmAudio.src) {
        this.bgmAudio.play().catch(() => {});
      } else {
        this.bgmAudio.pause();
      }
    }
  }

  public setBgmTracks(tracks: BgmTrack[], autoplay = false) {
    const prevId = this.bgmTracks[this.bgmIndex]?.id;
    this.bgmTracks = tracks;
    if (!tracks.length) {
      this.bgmAudio?.pause();
      return;
    }
    const found = prevId ? tracks.findIndex((t) => t.id === prevId) : 0;
    this.bgmIndex = found >= 0 ? found : 0;
    if (autoplay) {
      if (!this.bgmAudio || prevId !== tracks[this.bgmIndex].id || !this.bgmAudio.src) {
        this.loadBgmAt(this.bgmIndex, true);
      }
    } else if (this.bgmAudio && prevId !== tracks[this.bgmIndex].id) {
      // Drop stale source without initiating a preload while music is off.
      this.bgmAudio.pause();
      this.bgmAudio.removeAttribute("src");
    }
  }

  public getCurrentBgmTrack(): BgmTrack | null {
    return this.bgmTracks[this.bgmIndex] || null;
  }

  public getCurrentBgmIndex(): number {
    return this.bgmIndex;
  }

  private currentBgmVol(): number {
    if (this.bgmDucked && this.bgmDucking) {
      return Math.min(this.bgmVol, 0.05);
    }
    return this.bgmVol;
  }

  private setDuck(on: boolean) {
    this.bgmDucked = on;
    if (this.bgmAudio) {
      this.bgmAudio.volume = this.currentBgmVol();
    }
  }

  public loadBgmAt(index: number, autoplay = true) {
    if (!this.bgmTracks.length) return;
    this.bgmIndex = ((index % this.bgmTracks.length) + this.bgmTracks.length) % this.bgmTracks.length;
    if (!this.bgmAudio) {
      this.bgmAudio = new Audio();
      this.bgmAudio.preload = "auto";
      this.bgmAudio.addEventListener("ended", () => {
        if (this.bgmEnabled && this.bgmTracks.length > 0) {
          this.loadBgmAt(this.bgmIndex + 1, true);
        }
      });
    }
    const track = this.bgmTracks[this.bgmIndex];
    this.bgmAudio.src = track.url;
    this.bgmAudio.volume = this.currentBgmVol();
    try {
      this.bgmAudio.currentTime = 0;
    } catch {
      // ignore
    }
    if (autoplay && this.bgmEnabled) {
      this.bgmAudio.play().catch(() => {});
    }
  }

  public unlockBgm() {
    if (!this.bgmEnabled || !this.bgmTracks.length) return;
    if (!this.bgmAudio) {
      this.loadBgmAt(this.bgmIndex, true);
      return;
    }
    this.bgmAudio.volume = this.currentBgmVol();
    if (this.bgmAudio.paused) {
      this.bgmAudio.play().catch(() => {});
    }
  }

  public nextBgm(): BgmTrack | null {
    if (!this.bgmTracks.length) return null;
    this.loadBgmAt(this.bgmIndex + 1, this.bgmEnabled);
    return this.getCurrentBgmTrack();
  }

  public prevBgm(): BgmTrack | null {
    if (!this.bgmTracks.length) return null;
    this.loadBgmAt(this.bgmIndex - 1, this.bgmEnabled);
    return this.getCurrentBgmTrack();
  }

  public clearSfxCache() {
    this.sfxCache.clear();
  }

  public syncSfxSettings(enabled: boolean, vol: number, pack: SfxPack | null) {
    this.sfxEnabled = enabled;
    this.sfxVol = Math.max(0, Math.min(1, vol));
    if (this.activePack?.id !== pack?.id) {
      this.sfxCache.clear();
    }
    this.activePack = pack;
  }

  public playSfx(slot: string, packOverride?: SfxPack | null) {
    if (!this.sfxEnabled && !packOverride) return;
    const pack = packOverride ?? this.activePack;
    if (!pack || pack.kind === "builtin_synth") {
      playSynthSlot(slot, this.sfxVol);
      return;
    }
    const slotInfo = pack.slots.find((s) => s.slot === slot);
    if (!slotInfo?.url) {
      playSynthSlot(slot, this.sfxVol);
      return;
    }
    const key = `${pack.id}:${slot}:${slotInfo.fileName || ""}`;
    let audio = this.sfxCache.get(key);
    if (!audio) {
      audio = new Audio(`${slotInfo.url}?t=${Date.now()}`);
      audio.preload = "auto";
      this.sfxCache.set(key, audio);
    }
    audio.volume = this.sfxVol;
    try {
      audio.currentTime = 0;
    } catch {
      // ignore
    }
    audio.play().catch(() => playSynthSlot(slot, this.sfxVol));
  }

  public stopSpeak() {
    this.speakGen++;
    if (this.speakTimer !== null) {
      window.clearTimeout(this.speakTimer);
      this.speakTimer = null;
    }
    if (this.speakGuard !== null) {
      window.clearTimeout(this.speakGuard);
      this.speakGuard = null;
    }
    if (this.wordAudio) {
      try {
        this.wordAudio.pause();
        this.wordAudio.src = "";
      } catch {
        // ignore
      }
      this.wordAudio = null;
    }
    try {
      if ("speechSynthesis" in window) {
        window.speechSynthesis.cancel();
      }
    } catch {
      // ignore
    }
    this.setDuck(false);
  }

  /** 双通道朗读：优先播本地 /api/audio/word/<id>，404 回退系统 ja-JP 语音 */
  public async speakWord(wordId: number, kana: string, repeat = 2, rate = 0.85) {
    if (!this.sfxEnabled || !kana) return;
    this.stopSpeak();
    const gen = this.speakGen;
    const total = Math.max(1, Math.min(3, repeat));
    const localUrl = `/api/audio/word/${wordId}`;

    let hasLocal = false;
    try {
      const res = await fetch(localUrl, { method: "HEAD" });
      hasLocal = res.ok;
    } catch {
      hasLocal = false;
    }
    if (gen !== this.speakGen) return;

    if (hasLocal) {
      this.onSpeakSource?.("local");
      this.setDuck(true);
      let n = 0;
      const playNext = () => {
        if (gen !== this.speakGen) return;
        n++;
        const a = new Audio(localUrl);
        a.volume = 1;
        a.playbackRate = Math.max(0.6, Math.min(1.3, rate / 0.88));
        this.wordAudio = a;
        const done = () => {
          if (gen !== this.speakGen) return;
          if (n < total) {
            this.speakTimer = window.setTimeout(playNext, 850);
          } else {
            this.setDuck(false);
          }
        };
        a.onended = done;
        a.onerror = () => {
          if (gen === this.speakGen) {
            this.speakSystem(gen, kana, total, rate);
          }
        };
        a.play().catch(() => {
          if (gen === this.speakGen) {
            this.speakSystem(gen, kana, total, rate);
          }
        });
      };
      playNext();
      return;
    }

    this.speakSystem(gen, kana, total, rate);
  }

  private speakSystem(gen: number, kana: string, total: number, rate: number) {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) {
      this.onSpeakSource?.("none");
      this.setDuck(false);
      return;
    }
    this.refreshVoices();
    const voice = this.jpVoices.find((v) => /ja[-_]JP/i.test(v.lang)) || this.jpVoices[0];
    this.onSpeakSource?.(voice ? "system" : "none");
    this.setDuck(true);
    let n = 0;
    const fire = () => {
      if (gen !== this.speakGen) return;
      n++;
      const u = new SpeechSynthesisUtterance(kana);
      u.lang = "ja-JP";
      if (voice) u.voice = voice;
      u.rate = Math.max(0.55, Math.min(1.25, rate));
      u.volume = 1;
      let finished = false;
      const after = () => {
        if (finished || gen !== this.speakGen) return;
        finished = true;
        if (this.speakGuard !== null) {
          window.clearTimeout(this.speakGuard);
          this.speakGuard = null;
        }
        if (n < total) {
          this.speakTimer = window.setTimeout(fire, 900);
        } else {
          this.setDuck(false);
        }
      };
      u.onend = after;
      u.onerror = after;
      try {
        window.speechSynthesis.speak(u);
      } catch {
        after();
        return;
      }
      this.speakGuard = window.setTimeout(after, 6000);
    };
    fire();
  }
}

export const audioEngine = new AudioEngine();
