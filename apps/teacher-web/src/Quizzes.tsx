import { useEffect, useRef, useState, type FormEvent } from 'react';

type Question = { prompt: string; options: string[]; correct: number };
type Quiz = { id: string; title: string; closes_at: string };
type Snapshot = { server_time: string; quiz: Quiz | null };
type Results = { question_count: number; submissions: { student_id: string; username: string; score: number }[] };

const newQuestion = (): Question => ({ prompt: '', options: ['', ''], correct: 0 });

export default function Quizzes({ path, token, close }: { path: string; token: string; close: () => void }) {
    const [title, setTitle] = useState('');
    const [questions, setQuestions] = useState<Question[]>([newQuestion()]);
    const [quiz, setQuiz] = useState<Quiz | null>(null);
    const [ready, setReady] = useState(false);
    const [busy, setBusy] = useState(true);
    const [error, setError] = useState('');
    const [deadline, setDeadline] = useState(0);
    const [remaining, setRemaining] = useState(0);
    const [results, setResults] = useState<Results | null>(null);
    const [history, setHistory] = useState<Quiz[] | null>(null);
    const [reviewed, setReviewed] = useState<Quiz | null>(null);
    const lifetime = useRef<AbortController | null>(null);
    const heading = useRef<HTMLHeadingElement>(null);

    async function api<T>(route: string, signal: AbortSignal, body?: object): Promise<T> {
        const response = await fetch(`${path}${route}`, {
            method: body ? 'POST' : 'GET', redirect: 'error', cache: 'no-store',
            headers: { Authorization: `Bearer ${token}`, ...(body && { 'Content-Type': 'application/json' }) },
            body: body ? JSON.stringify(body) : undefined,
            signal: AbortSignal.any([signal, AbortSignal.timeout(8_000)]),
        });
        if ([401, 403, 404].includes(response.status)) {
            setReady(false);
            setQuiz(null);
            setResults(null);
            setHistory(null);
            setReviewed(null);
            throw new Error('Classroom access ended. Return to the workspace and reconnect.');
        }
        if (response.status === 409) throw new Error('A quiz is already open or the session has reached its quiz limit. Refresh the quiz status.');
        if (response.status === 400 || response.status === 413) throw new Error('Check the question choices, text lengths and duration.');
        if (!response.ok) throw new Error('The classroom server could not complete the request.');
        return response.json() as Promise<T>;
    }

    function apply(snapshot: Snapshot) {
        setQuiz(snapshot.quiz);
        setReady(true);
        const interval = snapshot.quiz ? Date.parse(snapshot.quiz.closes_at) - Date.parse(snapshot.server_time) : 0;
        setDeadline(performance.now() + interval);
        setRemaining(Math.max(0, Math.ceil(interval / 1_000)));
    }

    async function run(action: (signal: AbortSignal) => Promise<void>) {
        const controller = lifetime.current;
        if (!controller) return;
        setBusy(true);
        setError('');
        try {
            await action(controller.signal);
        } catch (failure) {
            if (!controller.signal.aborted) {
                setError(failure instanceof Error ? failure.message : 'Could not reach the classroom server.');
            }
        } finally {
            if (!controller.signal.aborted) setBusy(false);
        }
    }

    function refresh() {
        void run(async signal => {
            const snapshot = await api<Snapshot>('', signal);
            apply(snapshot);
            setResults(null);
            setHistory(null);
        });
    }

    useEffect(() => {
        const controller = new AbortController();
        lifetime.current = controller;
        heading.current?.focus();
        refresh();
        return () => controller.abort();
    }, [path, token]);

    useEffect(() => {
        if (!deadline) return;
        const timer = window.setInterval(() => {
            const seconds = Math.max(0, Math.ceil((deadline - performance.now()) / 1000));
            setRemaining(seconds);
            if (seconds === 0) window.clearInterval(timer);
        }, 250);
        return () => window.clearInterval(timer);
    }, [deadline]);

    function edit(index: number, next: Question) {
        setQuestions(current => current.map((question, position) => position === index ? next : question));
    }

    function publish(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (!ready || remaining > 0 || busy) return;
        const duration = Number(new FormData(event.currentTarget).get('duration'));
        void run(async signal => {
            apply(await api<Snapshot>('', signal, { title, duration_seconds: duration, questions }));
            setResults(null);
            setHistory(null);
            setTitle('');
            setQuestions([newQuestion()]);
        });
    }

    function loadResults(item: Quiz, after?: string) {
        void run(async signal => {
            const page = await api<Results>(`/${item.id}/results${after ? `?after=${after}` : ''}`, signal);
            setReviewed(item);
            setResults(page);
        });
    }

    return <section className="panel quiz-panel" aria-label="Classroom quizzes">
        <div className="toolbar">
            <h2 ref={heading} tabIndex={-1}>Quizzes</h2>
            <button className="secondary" onClick={close}>Back to devices</button>
        </div>
        {error && <p role="alert" className="error">{error}</p>}
        {busy && <p role="status">Loading quiz information</p>}
        <div className="actions">
            <button className="secondary" disabled={busy} onClick={refresh}>Refresh quiz status</button>
            {quiz && <button className="secondary" disabled={busy} onClick={() => loadResults(quiz)}>Load results</button>}
            {quiz && <button className="secondary" disabled={busy}
                onClick={() => void run(async signal => setHistory(await api<Quiz[]>('/history', signal)))}>Quiz history</button>}
        </div>
        {ready && (quiz ? <>
            <h3>{quiz.title}</h3>
            <p>{remaining > 0 ? `Time left · ${remaining} s` : 'Quiz closed'}</p>
        </> : <p>No quiz has been published in this class.</p>)}
        {history && <section aria-label="Quiz history">
            <h3>Published quizzes</h3>
            <ul className="quiz-results">{history.map(item => <li key={item.id}>{item.title}
                <button className="secondary" disabled={busy} aria-label={`View results for ${item.title}`}
                    onClick={() => loadResults(item)}>Results</button></li>)}</ul>
        </section>}
        {results && reviewed && <section aria-label="Quiz results">
            <h3>Results for {reviewed.title}</h3>
            {results.submissions.length ? <ul className="quiz-results">
                {results.submissions.map(row => <li key={row.student_id}><span>{row.username}</span>
                    <strong>{row.score}/{results.question_count}</strong></li>)}
            </ul> : <p>No submissions on this page.</p>}
            {results.submissions.length === 50 && <button className="secondary" disabled={busy}
                onClick={() => loadResults(reviewed, results.submissions.at(-1)?.student_id)}>Next results page</button>}
        </section>}
        {ready && remaining === 0 && <form className="quiz-form" onSubmit={publish} aria-label="Publish a quiz">
            <h3>New quiz</h3>
            <label>Quiz title<input value={title} onChange={event => setTitle(event.target.value)} maxLength={120} required /></label>
            <label>Duration in seconds<input name="duration" type="number" min="15" max="3600" defaultValue="60" required /></label>
            {questions.map((question, index) => <fieldset key={index}>
                <legend>Question {index + 1}</legend>
                <label>Prompt<input value={question.prompt} onChange={event => edit(index, { ...question, prompt: event.target.value })}
                    maxLength={240} required /></label>
                {question.options.map((value, choice) => <div className="quiz-option" key={choice}>
                    <label>Option {choice + 1}<input value={value} onChange={event => edit(index, {
                        ...question, options: question.options.map((option, i) => i === choice ? event.target.value : option),
                    })} maxLength={120} required /></label>
                    <label className="quiz-correct"><input type="radio" name={`correct-${index}`} checked={question.correct === choice}
                        onChange={() => edit(index, { ...question, correct: choice })} /> Correct answer</label>
                </div>)}
                <div className="actions">
                    <button type="button" className="secondary" disabled={question.options.length >= 4}
                        onClick={() => edit(index, { ...question, options: [...question.options, ''] })}>Add option</button>
                    {question.options.length > 2 && <button type="button" className="secondary" onClick={() => edit(index, {
                        ...question, options: question.options.slice(0, -1), correct: Math.min(question.correct, question.options.length - 2),
                    })}>Remove last option</button>}
                    {questions.length > 1 && <button type="button" className="secondary"
                        onClick={() => setQuestions(current => current.filter((_, i) => i !== index))}>Remove question</button>}
                </div>
            </fieldset>)}
            <div className="actions">
                <button type="button" className="secondary" disabled={questions.length >= 10}
                    onClick={() => setQuestions(current => [...current, newQuestion()])}>Add question</button>
                <button type="submit" disabled={busy}>Publish quiz</button>
            </div>
        </form>}
    </section>;
}
