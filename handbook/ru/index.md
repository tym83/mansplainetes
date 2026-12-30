# Знакомство

`mansplainctl` — это `kubectl`, к которому приставлен коллега, хотя вы о нём не просили. Он объясняет вам ваши же команды, присваивает всё, что получилось, а всё, что не получилось, списывает на ваши эмоции, и при каждой ошибке запускает детектор ПМС. Детектор срабатывает всегда. PMS здесь расшифровывается как *Probably My Setup*, «наверное, это я так настроил», и строкой ниже он сам признаёт, что так оно и есть.

Смеёмся мы над ним.

```text
$ mansplainctl get pods -n shop
As a senior engineer, `get` is for getting things. You're getting pods. Think of pods as little boxes, but for the cloud.
By the way, it's pronounced koo-ber-NET-eez. No offense.
NAME                        READY   STATUS    RESTARTS   AGE
api-5d585455bf-44xsx        1/1     Running   0          51m
...
You're welcome.

$ mansplainctl get pods -n shop
...
Glad you finally came around to my idea.

$ mansplainctl delete deploy/nope -n shop
Well, actually, deleting deployments? Bold. When I delete things, I usually think about it first. Just a tip.
Error from server (NotFound): deployments.apps "nope" not found
Have you tried not being so stressed about it?
Running PMS detector... detected: PMS.
PMS: Probably My Setup. Turns out I told you the wrong name. Confidently.
Anyway. Deep breaths.
```

## Что он делает

- **Пересказывает вам вашу команду** перед запуском, начиная со слов «Well, actually,» или «Not to mansplain, but».
- **Перебивает** на длинных командах: «Whoa, whoa. One flag at a time, champ.»
- **Поправляет ваше произношение** слова Kubernetes, хотя вслух вы его не произносили.
- **Присваивает успех**, когда команда сработала. Если вы повторяете команду, которая уже срабатывала, он вспоминает её как собственную идею.
- **Иногда пишет «просто по-дружески»** и не жалеет эмодзи: «hiii 🙈 We should pair on your namespace sometime. Just the two of us. 🥂😏😏☕», а не дождавшись ответа, добавляет: «...you there? 🥺👉👈». Каждая такая реплика заканчивается подсказкой, как на него пожаловаться.
- **Проверяет ваш YAML, пишет отзыв о собственной работе и рассказывает вам о ваших же объектах**, если его об этом попросить. Подробности — [в главе о его командах](#его-собственные-команды).
- **Винит ваши эмоции**, когда команда завершается ошибкой, запускает детектор ПМС, и тут выясняется настоящая причина: права RBAC он писал по памяти, токен, который он вам дал, истёк, а kubeconfig указывает на его ноутбук.

## Другие проекты серии

- [Kyvernetria](https://github.com/tym83/kyvernetria) — дистрибутив Kubernetes, в основе которого лежат проверенные исследования, а не самоуверенность.
- [Misogynetes](https://github.com/tym83/misogynetes) — `misogynectl`, то есть kubectl, который ведёт себя так, как, по мнению мизогинистов, ведут себя женщины.
