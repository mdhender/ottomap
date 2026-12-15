import { Form, Head } from '@inertiajs/react'
import { MapIcon } from '@heroicons/react/20/solid'
import { Button } from '../../components/ui/button'
import { ErrorMessage, Field, Label } from '../../components/ui/fieldset'
import { Heading } from '../../components/ui/heading'
import { Input } from '../../components/ui/input'
import { Link } from '../../components/ui/link'
import { Text } from '../../components/ui/text'

export default function Register() {
  return (
    <div className="flex min-h-screen flex-col justify-center bg-zinc-50 px-6 py-12 text-zinc-950 dark:bg-zinc-950 dark:text-white">
      <Head title="Create Account — Ottomap" />

      <div className="mx-auto w-full max-w-sm">
        <div className="mb-8 flex items-center justify-center gap-3">
          <Link href="/" className="flex items-center gap-3">
            <div className="flex size-9 items-center justify-center rounded-lg bg-zinc-900 text-white dark:bg-white dark:text-zinc-950">
              <MapIcon className="size-5" />
            </div>
            <Heading level={1} className="text-lg/6">
              Ottomap
            </Heading>
          </Link>
        </div>

        <div className="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs dark:border-zinc-800 dark:bg-zinc-900">
          <Heading level={2} className="text-base">
            Create an Ottomap account
          </Heading>
          <Text className="mt-1 text-sm">
            Save and reopen your <code className="font-mono text-xs">.ottomap</code> worlds in persistent cloud storage.
          </Text>

          <Form action="/register" method="post" className="mt-6 space-y-5">
            {({ errors, processing }) => (
              <>
                <Field>
                  <Label>Name</Label>
                  <Input
                    name="name"
                    type="text"
                    autoComplete="name"
                    required
                    invalid={Boolean(errors.name)}
                  />
                  {errors.name && <ErrorMessage>{errors.name}</ErrorMessage>}
                </Field>

                <Field>
                  <Label>Email</Label>
                  <Input
                    name="email"
                    type="email"
                    autoComplete="email"
                    required
                    invalid={Boolean(errors.email)}
                  />
                  {errors.email && <ErrorMessage>{errors.email}</ErrorMessage>}
                </Field>

                <Field>
                  <Label>Password</Label>
                  <Input
                    name="password"
                    type="password"
                    autoComplete="new-password"
                    required
                    invalid={Boolean(errors.password)}
                  />
                  {errors.password && <ErrorMessage>{errors.password}</ErrorMessage>}
                </Field>

                <Field>
                  <Label>Confirm password</Label>
                  <Input
                    name="password_confirmation"
                    type="password"
                    autoComplete="new-password"
                    required
                  />
                </Field>

                <Button type="submit" className="w-full" disabled={processing}>
                  {processing ? 'Creating account…' : 'Create account'}
                </Button>
              </>
            )}
          </Form>
        </div>

        <p className="mt-6 text-center text-sm text-zinc-600 dark:text-zinc-400">
          Already have an account?{' '}
          <Link href="/login" className="font-medium text-zinc-950 hover:underline dark:text-white">
            Sign in
          </Link>
        </p>
        <p className="mt-2 text-center text-xs text-zinc-500">
          <Link href="/" className="hover:underline">
            Continue without an account
          </Link>
        </p>
      </div>
    </div>
  )
}
