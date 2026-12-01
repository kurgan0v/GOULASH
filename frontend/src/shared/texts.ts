/** Every text of the interface. */
export const texts = {
  brand: 'Поиск поставщиков',
  brandNote: 'для food-бизнеса',
  nav: { search: 'Поиск', shortlist: 'Избранное' },
  documentTitle: {
    home: 'Поиск поставщиков продуктов питания',
    search: (category: string) => `${category}: поставщики`,
    shortlist: 'Избранные поставщики',
    notFound: 'Страница не найдена',
  },

  home: {
    title: 'Найдём поставщиков продуктов и упаковки за пару минут',
    lead: 'Укажите, что вы закупаете и где. Сервис соберёт поставщиков из 2ГИС, Яндекс Карт и поиска Яндекса, прочитает их условия, проверит компании в государственном реестре и подскажет, кому написать первым.',
    examples: 'Например:',
    historyTitle: 'Ваши недавние поиски',
    howTitle: 'Как это работает',
    how: [
      {
        title: 'Ищем в нескольких источниках',
        text: '2ГИС и Яндекс Карты дают оптовые компании вашего города с телефонами и рейтингом, веб-поиск находит производителей с собственными сайтами.',
      },
      {
        title: 'Читаем сайты поставщиков',
        text: 'Главная страница и контакты каждого сайта разбираются языковой моделью: минимальный заказ, цены, сертификаты, доставка, регион работы.',
      },
      {
        title: 'Проверяем факты',
        text: 'Телефон, почта и ИНН попадают в карточку, только если они есть в источнике. Компании с ИНН проверяются в реестре: действующая ли и сколько лет работает.',
      },
      {
        title: 'Ранжируем и советуем',
        text: 'Каждому поставщику начисляются баллы по понятным правилам, а в начале выдачи — короткая рекомендация, с кем связаться в первую очередь.',
      },
    ],
  },

  form: {
    category: 'Что ищете',
    categoryPlaceholder: 'Например, сыр моцарелла',
    region: 'Город или регион',
    regionPlaceholder: 'Например, Казань',
    submit: 'Найти поставщиков',
    categoryRequired: 'Укажите товар или категорию',
    regionRequired: 'Укажите город',
    fieldRule: 'От 2 символов: буквы, цифры и обычные знаки препинания',
  },
  exampleCategories: [
    'Сыр моцарелла',
    'Мука пшеничная высшего сорта',
    'Крафт-упаковка для выпечки',
    'Охлаждённое филе курицы',
    'Кофе в зёрнах',
    'Растительное масло',
  ],
  cities: [
    'Москва',
    'Санкт-Петербург',
    'Новосибирск',
    'Екатеринбург',
    'Казань',
    'Нижний Новгород',
    'Краснодар',
    'Самара',
    'Ростов-на-Дону',
    'Уфа',
    'Челябинск',
    'Воронеж',
    'Пермь',
    'Красноярск',
    'Тюмень',
  ],

  stages: {
    queued: 'В очереди',
    discovering: 'Ищем в 2ГИС, Яндекс Картах и интернете',
    reading_sites: 'Читаем сайты поставщиков',
    analyzing: 'Разбираем условия поставщиков',
    checking_companies: 'Проверяем компании в реестре',
    ranking: 'Ранжируем и готовим рекомендацию',
    done: 'Готово',
    failed: 'Не удалось',
  },
  progress: {
    title: 'Собираем поставщиков',
    note: 'Обычно это занимает одну-две минуты. Страницу можно не закрывать: результаты появятся сами.',
    counts: (found: number, checked: number) =>
      found === 0 ? 'Ищем кандидатов…' : `Найдено кандидатов: ${found}, разобрано: ${checked}`,
  },
  searchErrors: {
    sources_unavailable:
      'Источники сейчас недоступны. Попробуйте повторить поиск через несколько минут.',
    analysis_failed:
      'Не удалось разобрать найденных поставщиков. Попробуйте повторить поиск позже.',
    timeout: 'Поиск занял слишком много времени. Попробуйте уточнить запрос.',
    interrupted: 'Поиск был прерван. Запустите его ещё раз.',
    internal: 'Что-то пошло не так. Попробуйте ещё раз.',
  },
  retry: 'Искать снова',

  feed: {
    title: 'Ход поиска',
    show: (n: number) => `Ход поиска: ${n} ${plural(n, 'шаг', 'шага', 'шагов')}`,
    sources: { '2gis': '2ГИС', yandex_maps: 'Яндекс Карты', web: 'Поиск Яндекса' },
    plan: (maps: string[], web: string[]) =>
      `Запросы: на картах — ${maps.join(', ')}; в поиске — ${web.join(', ')}`,
    triage: (results: number, suppliers: number, directories: number) =>
      `Разобрали выдачу: ${results} ${plural(results, 'сайт', 'сайта', 'сайтов')}, из них поставщиков ${suppliers}, каталогов ${directories}`,
    source: (name: string, found: number) => `${name}: найдено ${found}`,
    sourceFailed: (name: string) => `${name}: источник не ответил`,
    merged: (found: number, companies: number, kept: number) =>
      `Найдено записей: ${found}, это ${companies} ${plural(companies, 'компания', 'компании', 'компаний')}` +
      (kept < companies ? `, разбираем первые ${kept}` : ''),
    sites: (read: number, requested: number) => `Прочитано страниц сайтов: ${read} из ${requested}`,
    kept: (name: string) => `${name} — подходит`,
    likely: (name: string) => `${name} — вероятно подходит, ассортимент уточнить`,
    dropped: (name: string, reason: string) =>
      `${name} — не подходит${reason ? `: ${reason}` : ''}`,
    failed: (name: string) => `${name} — не удалось разобрать`,
    company: (name: string, inn: string, status: string) => `${name}, ИНН ${inn}: ${status}`,
    companyNotFound: 'нет в реестре',
    byName: 'найдена по названию',
    okved: (codes: string[]) => `Коды ОКВЭД для реестра: ${codes.join(', ')}`,
    registry: (found: number) =>
      `Реестр ФНС: ${found} ${plural(found, 'действующая компания', 'действующие компании', 'действующих компаний')} с этими кодами`,
    registryShown: (matched: number, shown: number) =>
      `Реестр ФНС: совпало с найденными ${matched}, ещё ${shown} показаны отдельным списком`,
    registryFailed: 'Реестр ФНС не ответил',
    done: (n: number) => `Готово: ${n} ${plural(n, 'поставщик', 'поставщика', 'поставщиков')}`,
    waiting: 'Ждём первых результатов…',
  },
  registry: {
    title: 'Ещё в реестре ФНС',
    lead: 'Действующие компании города с подходящими кодами ОКВЭД и выручкой от 10 млн ₽, которых нет на картах и в поиске. Контактов в реестре нет: их можно найти по названию.',
    inn: 'ИНН',
    okved: 'ОКВЭД',
    revenue: (amount: string, year: number) => `выручка ${amount} за ${year}`,
    noRevenue: 'выручка не опубликована',
    card: 'Карточка компании',
    find: 'Найти в Яндексе',
  },
  costs: {
    label: 'Стоимость поиска',
    model: 'Языковая модель',
    maps: '2ГИС и Яндекс Карты',
    web: 'Поиск Яндекса',
    exact: 'точно',
    estimate: 'оценка по тарифу',
  },

  results: {
    count: (n: number) => `${n} ${plural(n, 'поставщик', 'поставщика', 'поставщиков')}`,
    empty:
      'Поставщиков по этому запросу не нашлось. Попробуйте назвать товар иначе или выбрать соседний город.',
    filteredEmpty: 'Под выбранные фильтры никто не подходит.',
    resetFilters: 'Сбросить',
    filtersTitle: 'Фильтры и сортировка',
    filtersButton: (n: number) => (n > 0 ? `Фильтры · ${n}` : 'Фильтры'),
    show: (n: number) => `Показать ${n}`,
    newSearch: 'Новый поиск',
    sortLabel: 'Сортировка',
    sort: { score: 'По рейтингу сервиса', completeness: 'По полноте данных', name: 'По названию' },
    filters: {
      inRegion: 'Работают в регионе',
      withPhone: 'Есть телефон',
      withCertificates: 'Есть сертификаты',
      withPrice: 'Указаны цены',
      manufacturers: 'Только производители',
      exact: 'Товар назван у поставщика',
    },
    compare: (n: number) => `Сравнить (${n})`,
    compareTitle: 'Сравнение поставщиков',
    compareHint: 'Отметьте от двух поставщиков, чтобы сравнить их в таблице',
    cached: 'Результаты поиска за последние сутки',
  },

  advice: {
    title: 'Рекомендация',
    subtitle: 'Составлена языковой моделью по собранным фактам',
    first: 'Кому написать первым',
  },

  card: {
    score: 'Баллы',
    scoreHint: 'Как посчитаны баллы',
    position: (n: number) => `№${n}`,
    minOrder: 'Минимальный заказ',
    price: 'Цена',
    delivery: 'Доставка',
    certificates: 'Документы и сертификаты',
    regions: 'Регион работы',
    products: 'Ассортимент',
    contacts: 'Контакты',
    website: 'Сайт',
    address: 'Адрес',
    inn: 'ИНН',
    sources: 'Источники',
    noData: 'не указано',
    rating: (value: number, reviews: number, source: string) =>
      `${value.toFixed(1)} · ${reviews} ${plural(reviews, 'отзыв', 'отзыва', 'отзывов')} в ${source}`,
    registered: (year: number) => `в реестре с ${year} года`,
    revenue: (amount: string, year: number) => `выручка ${amount} за ${year}`,
    likely: 'Ассортимент уточнить',
    likelyHint: 'Поставщик работает с этой группой товаров, но сам товар в источниках не назван',
    servesRegion: {
      yes: 'Работает в вашем регионе',
      no: 'Не работает в вашем регионе',
      unknown: 'Регион не указан',
      '': '',
    },
    compare: 'Сравнить',
    save: 'В избранное',
    saved: 'В избранном',
    remove: 'Убрать из избранного',
    note: 'Заметка',
    notePlaceholder: 'Например: прислали прайс, ждём образцы до пятницы',
    noteSave: 'Сохранить заметку',
    noteSaved: 'Заметка сохранена',
    status: 'Статус',
    copy: 'Скопировать',
    copied: 'Скопировано',
  },
  kinds: {
    manufacturer: 'Производитель',
    distributor: 'Дистрибьютор',
    wholesaler: 'Оптовая компания',
    importer: 'Импортёр',
    unknown: 'Тип не указан',
    '': 'Тип не указан',
  },
  companyStatus: {
    active: 'Действующая компания',
    liquidating: 'В стадии ликвидации',
    liquidated: 'Компания ликвидирована',
    bankrupt: 'Банкротство',
    reorganizing: 'Реорганизация',
  },
  sourceKinds: {
    web: 'Сайт',
    '2gis': '2ГИС',
    yandex_maps: 'Яндекс Карты',
    register: 'Реестр',
  },
  ratingSources: { '2gis': '2ГИС', yandex_maps: 'Яндекс Картах' },
  reasons: {
    category_confirmed: 'товар назван у поставщика',
    category_unconfirmed: 'товар не назван, только похожая группа',
    serves_region: 'работает в вашем регионе',
    wrong_region: 'не работает в вашем регионе',
    company_inactive: 'компания не действует по данным реестра',
    established_company: 'в реестре больше трёх лет',
    solid_revenue: 'выручка от 10 млн ₽ по отчётности',
    manufacturer: 'производитель',
    distributor: 'дистрибьютор или оптовик',
    has_phone: 'есть телефон',
    has_email: 'есть электронная почта',
    no_contacts: 'нет телефона и почты',
    has_website: 'есть сайт',
    has_certificates: 'указаны сертификаты',
    has_min_order: 'указан минимальный заказ',
    has_price: 'указаны цены',
    has_delivery: 'указаны условия доставки',
    well_rated: 'высокий рейтинг на картах',
  },
  reasonsBase: 'Базовые баллы',

  shortlist: {
    title: 'Избранные поставщики',
    lead: 'Здесь собраны поставщики, которых вы отметили. Ведите статус переговоров, оставляйте заметки и сравнивайте условия.',
    empty:
      'Пока никого нет. Откройте результаты поиска и нажмите «В избранное» у подходящего поставщика.',
    toSearch: 'Перейти к поиску',
    export: 'Скачать таблицу',
    exportFile: 'поставщики.csv',
    filterAll: 'Все статусы',
    fromSearch: (category: string, region: string) => `${category}, ${region}`,
  },
  statuses: {
    new: 'Новый',
    contacted: 'Написали',
    negotiating: 'Ведём переговоры',
    rejected: 'Не подходит',
  },
  columns: {
    supplier: 'Поставщик',
    score: 'Баллы',
    status: 'Статус',
    kind: 'Тип',
    region: 'Регион',
    minOrder: 'Мин. заказ',
    price: 'Цена',
    delivery: 'Доставка',
    certificates: 'Сертификаты',
    company: 'Реестр',
    rating: 'Рейтинг',
    contacts: 'Контакты',
    note: 'Заметка',
    search: 'Запрос',
  },

  errors: {
    rate_limited: (seconds: number | null) =>
      seconds
        ? `Слишком много поисков подряд. Попробуйте через ${formatWait(seconds)}.`
        : 'Слишком много запросов подряд. Подождите немного.',
    daily_budget_exhausted:
      'На сегодня лимит новых поисков исчерпан. Уже выполненные поиски доступны, новые можно будет запустить завтра.',
    invalid_category: 'Проверьте поле «Что ищете»: от 2 до 100 символов, без специальных знаков.',
    invalid_region:
      'Проверьте поле «Город или регион»: от 2 до 80 символов, без специальных знаков.',
    invalid_note: 'Заметка слишком длинная: не больше 2000 символов.',
    not_found: 'Не нашли такую страницу или поставщика.',
    network: 'Нет связи с сервисом. Проверьте интернет и попробуйте снова.',
    generic: 'Что-то пошло не так. Попробуйте ещё раз.',
  },
  notFound: { title: 'Такой страницы нет', back: 'На главную' },
} as const;

/** Picks the Russian plural form for n: 1 поставщик, 2 поставщика, 5 поставщиков. */
export function plural(n: number, one: string, few: string, many: string): string {
  const mod10 = n % 10;
  const mod100 = n % 100;
  if (mod10 === 1 && mod100 !== 11) return one;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

function formatWait(seconds: number): string {
  if (seconds < 60) return `${seconds} ${plural(seconds, 'секунду', 'секунды', 'секунд')}`;
  const minutes = Math.ceil(seconds / 60);
  return `${minutes} ${plural(minutes, 'минуту', 'минуты', 'минут')}`;
}
