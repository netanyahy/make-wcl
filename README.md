# make-wcl 1.8.0

Установщик и конфигуратор White Cat Linux. Для установки с Live ISO нужны права root и [Fertege](https://github.com/netanyahy/fertege-pkg) 1.1.0.

В Live-системе запустите `make-wcl`, выберите диск и параметры, сохраните настройки. Команда `make-wcl install` покажет сводку. Проверьте диск перед вводом `YES`. Автоматическая разметка удаляет данные на выбранном диске.

В установленной системе используйте `sudo make-wcl apply --dry-run` для предварительного просмотра изменений из `/etc/wcl.conf`. Файл `/etc/make-wcl.conf` может содержать пароли. Не публикуйте его.

## Сборка и тесты

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build -o make-wcl .
```

Для проверки загрузки и переноса пакетника в одноразовой Linux-среде с Fertege в PATH и доступом к сети выполните от root

```sh
WCL_TEST_REPOSITORY=1 go test -count=1 -run '^TestManagerBootstrap$'
```

Тест использует временные каталоги и не выполняет разметку.
