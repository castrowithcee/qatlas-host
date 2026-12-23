---
title: Neuer Benutzer
keywords: [neuer Benutzer, anlegen, Startpasswort, SSH-Schlüssel]
---
# Neuer Benutzer

Das Formular legt ein lokales Konto an. Der Benutzer muss das Startpasswort beim ersten Login ändern.

- Name: Kleinbuchstaben, Ziffern, _ und -, höchstens 32. Der Name muss frei sein und darf nicht root sein.
- Startpasswort und Wiederholen: beim Tippen verborgen, nie Teil einer Befehlszeile. Beide müssen übereinstimmen.
- Admin: Administrator mit sudo und Zugang zu Qatlas Host.
- Docker: Zugang zu Docker, praktisch gleichbedeutend mit root.
- Weitere Gruppen: {toggle} hakt eine Gruppe an, mehrere zugleich sind möglich.
- SSH-Schlüssel: optional, ein öffentlicher Schlüssel je Zeile im Format von authorized_keys, danach nicht mehr angezeigt.
- {next} und {prev} wechseln zwischen den Feldern, {left} und {right} wechseln die Auswahl.
- {save} prüft die Eingaben und führt zur Frage mit den Befehlen. Eine falsche Eingabe bleibt mit ihrem Grund im Formular. {back} verwirft das Formular.
