import { useNavigate } from '@tanstack/react-router';
import { Alert, AutoComplete, Button, Form, Input } from 'antd';
import { useEffect, useRef, useState } from 'react';

import { useStartSearch } from '@/entities/queries';
import { errorMessage } from '@/shared/lib/format';
import { texts } from '@/shared/texts';

interface Values {
  category: string;
  region: string;
}

/** The same rule the API checks: letters, digits, spaces and ordinary punctuation. */
const fieldPattern = /^[\p{L}\p{N} .,\-–()/&«»"'№+%:]+$/u;

/** Delay between the letters of an example typed into the form. */
const typingStepMs = 22;

const rules = (required: string, max: number) => [
  { required: true, whitespace: true, message: required },
  { min: 2, max, pattern: fieldPattern, message: texts.form.fieldRule },
];

interface Props {
  initial?: Partial<Values>;
  /** Shows the example categories under the form. */
  withExamples?: boolean;
}

export function SearchForm({ initial, withExamples = false }: Props) {
  const [form] = Form.useForm<Values>();
  const start = useStartSearch();
  const navigate = useNavigate();
  const [regionQuery, setRegionQuery] = useState('');
  const typing = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearInterval(typing.current), []);

  // Types the example into the field letter by letter, then moves to the city; at once when the system asks for less motion.
  const fillExample = (example: string) => {
    window.clearInterval(typing.current);
    const done = () => document.getElementById('region')?.focus();
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      form.setFieldValue('category', example);
      done();
      return;
    }
    let n = 0;
    typing.current = window.setInterval(() => {
      n++;
      form.setFieldValue('category', example.slice(0, n));
      if (n >= example.length) {
        window.clearInterval(typing.current);
        done();
      }
    }, typingStepMs);
  };

  const cities = texts.cities
    .filter((c) => c.toLowerCase().includes(regionQuery.trim().toLowerCase()))
    .map((c) => ({ value: c }));

  const submit = (v: Values) => {
    start.mutate(
      { category: v.category.trim(), region: v.region.trim() },
      {
        onSuccess: (s) => void navigate({ to: '/searches/$searchId', params: { searchId: s.id } }),
      },
    );
  };

  return (
    <div>
      <Form
        form={form}
        layout="vertical"
        requiredMark={false}
        initialValues={initial}
        onFinish={submit}
        className="search-form"
      >
        <div className="search-form-row">
          <Form.Item
            name="category"
            label={texts.form.category}
            rules={rules(texts.form.categoryRequired, 100)}
            className="search-form-category"
          >
            <Input
              size="large"
              placeholder={texts.form.categoryPlaceholder}
              maxLength={100}
              autoComplete="off"
            />
          </Form.Item>
          <Form.Item
            name="region"
            label={texts.form.region}
            rules={rules(texts.form.regionRequired, 80)}
            className="search-form-region"
          >
            <AutoComplete
              size="large"
              options={cities}
              showSearch={{ onSearch: setRegionQuery }}
              placeholder={texts.form.regionPlaceholder}
              maxLength={80}
            />
          </Form.Item>
          <Form.Item label=" " className="search-form-submit">
            <Button type="primary" size="large" htmlType="submit" loading={start.isPending} block>
              {texts.form.submit}
            </Button>
          </Form.Item>
        </div>
      </Form>
      {start.isError && <Alert type="error" showIcon title={errorMessage(start.error)} />}
      {withExamples && (
        <div className="examples">
          <span className="examples-label">{texts.home.examples}</span>
          <div className="examples-list">
            {texts.exampleCategories.map((c) => (
              <button key={c} type="button" className="chip" onClick={() => fillExample(c)}>
                {c}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
