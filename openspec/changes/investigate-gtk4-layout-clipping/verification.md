# Исследование обрезки в GTK4

## Воспроизведение

Linux Mint 22.3 amd64, Go 1.26.5, GTK 4.14.5, purego 0.11.2. Отдельный Xvfb (X11, без оконного менеджера), Adwaita, масштаб 1, Cairo. Команду запускать из корня проекта только через отдельный Xvfb. XTEST из libXtst.so.6 отправляет события мыши и клавиатуры на этот дисплей.

```sh
CGO_ENABLED=0 GTK_A11Y=none GTK_THEME=Adwaita GDK_SCALE=1 GDK_BACKEND=x11 GSK_RENDERER=cairo GOLPHI_CLIP=control xvfb-run -a go test -timeout 4m -count=1 -v -run '^TestLayoutClipProbe$' ./internal/backend/gtk4
```

Контроль без обрезки прошёл. В клиенте 800×620 при боковых полосах 250 и 300 заданы Bounds (250,20,400,80) и предполагаемый Clip (250,20,250,80). GTK выделила (250,20,400,80). В точке (550,60) за правым краем Clip обнаружены пурпурный пиксель, попадание в кнопку и ровно один clicked. Стенд обнаруживает выход за границу. Все проверки автоматические. Xvfb сообщает об отсутствии ускорения DRI3.
