// Two languages that don't exist, for tests only. In both, every text stands in [brackets], so whatever has none was never
// sent through the page's words. en-xa is English with accents, 40% longer, as German or Finnish are. ar-xb runs from right to left.
import {texts} from './fake.mjs';
const ACCENTS = Object.fromEntries([...'aàbƀcçdðeéfƒgĝhĥiîjĵkķlļmɱnñoöpþrŕsštţuûvṽwŵxẋyýzžAÀCÇDÐEÉGĜHĤIÎLĻMṀNÑOÖPÞRŔSŠTŢUÛWŴYÝ'].reduce((l, c, i, a) => i % 2 ? l : [...l, [c, a[i + 1]]], []));
/** The same words, 40% longer: letters are doubled, so single words get longer too, not only sentences. */
const longer = text => {
  const parts = text.split(/(\{\w+\})/), letters = parts.filter((_, i) => i % 2 === 0).join('').length; let more = Math.ceil(letters * 1.4) - letters - 2; // two are the brackets
  const each = more / (text.match(/[a-z]/gi)?.length || 1); let due = 0;
  return parts.map((s, i) => i % 2 ? s : [...s].map(c => { const a = ACCENTS[c] ?? c; if (!/[a-z]/i.test(c)) return a; due += each; let out = a; while (due >= 1 && more > 0) { out += a.toLowerCase(); due--; more--; } return out; }).join('')).join('');
};
const make = {'en-xa': t => `[${longer(t)}]`, 'ar-xb': t => `[\u202e${t}\u202c]`};
/** What fake() takes for a pretend language: {language, words, rtl}. */
export const pretend = code => ({language: code, words: {[code]: Object.fromEntries(Object.entries(texts()).filter(([k]) => k !== 'app.name').map(([k, t]) => [k, make[code](t)]))}});
