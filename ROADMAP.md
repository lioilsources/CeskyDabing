# ROADMAP — CeskyDabing

Lokální AI dabing dětských seriálů EN → CS pro rodinu: Go orchestrátor + Python model workery (ASR, TTS, separace)

Rozdíl mezi plánem a skutečným stavem k **31. 12. 2026**, ověřeno proti hlavní větvi repa. Co z repa ověřit nejde, je označené „neověřeno“.

## Stav

- Stav: aktivní
- Poslední commit 2026-12-14

## Zbývá

- [ ] Dokončit M0 (workery jako služby SPARKu přes broker, sdílené úložiště, smoke modelů na sm_121) a M1 hrubý dabing end-to-end (`Prompts/01-PLAN-M0-dokonceni-M1.md` fáze B–C; od 12. 11. přibyly assign-review a vlastní hlas, stav fáze neověřen)
- [ ] M4 launchd služba `dub serve` (`README.md`)
- [ ] Strategie hlasů: nahrané hlasy (B) a hlídání vlastních práv jsou v kódu (`docs/tts.md`)

## Údržba

Po milníku odškrtni hotové, doplň nové a oprav datum. Podrobnosti patří do plánů, tady je jen výtah.
