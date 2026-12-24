# Установка и настройка
## Docker
```bash
curl -fsSL https://get.docker.com | sh
```

## .env 
Создаем .env с такими параметрами
```bash
nano .env # или vim вместо nano, вам как удобно
```

**Вставляем в `.env` текст ниже и заполняем своими данными от панели и прочие**
```bash
# REMNAWAVE
REMNA_PANEL=https://domen.com/auth/login?123
REMNA_LOGIN=login
REMNA_PASS=password
REMNA_TOKEN= #token взять в панеле 
# нужно зайти в "Внутрении сквады" и скопировать нужный uuid
REMNA_SQUAD_UUID=

# telegram
TELEGRAM_TOKEN=
TELEGRAM_SUPPORT=
TELEGRAM_ADMIN_ID=

# Платежная система. Вписать platega или fake. Fake подходит для 
# тестирования, платежи считатаются удачными через 5 секунд
PAYMENT_PROVIDER=platega

# PLATEGA
PLATEGA_RETURN_URL=https://t.me/
PLATEGA_API_KEY=
PLATEGA_MERCHANT_ID=

# Цена за 30 дней. Остальные сроки считаются пропорционально:
PRICE_PER_MONTH=200

INITIAL_PRICE_DAYS1=30
INITIAL_PRICE_DAYS2=60
INITIAL_PRICE_DAYS3=90
INITIAL_PRICE_DAYS4=120

# Как показывать срок в тарифах: days или months.
# months показывает целые 30-дневные сроки как 1 мес., 2 мес. и т.д.
PRINT_PERIOD=months

DEVICE_LIMIT=2
TRAFFIC_LIMIT=350
MAX_DEVICE_LIMIT=5
EXTRA_DEVICE_PRICE=10
RESET_TRAFFIC_PRICE=50
TRIAL_DAYS=30

# Автоподключение Happ/Incy. 
# WEB_ADDR адрес HTTP-страницы внутри контейнера,
# AUTO_CONNECT_SUB домен для подписки. LINK_SECRET ключ подписи, указать рандомные символы.
WEB_ADDR=:8080
AUTO_CONNECT_SUB=your-domain.ngrok-free.dev
LINK_SECRET=change_me
```

# Makefile
**Перезапуск**
```bash
make restart
```

**Полное обновление бота**
## Обновление
```bash
make server
```

**Остановка бота**
```bash
make stop
```

## Миграции базы

Схема обновляется автоматически при старте бота и `host_manager`: миграции лежат в `internal/platform/postgres/migrations` и встроены в бинарь. Вручную:

```bash
make migrate-status  # какие миграции применены
make migrate-up      # применить новые
make migrate-down    # откатить последнюю новую миграцию
make migrate-version # текущая и последняя версия схемы
```

